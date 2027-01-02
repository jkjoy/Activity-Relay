package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yukimochi/Activity-Relay/models"
)

const (
	adminSessionCookieName = "relay_admin_session"
	adminSessionPrefix     = "relay:admin:session:"
	adminFailPrefix        = "relay:admin:fail:"
	adminBanPrefix         = "relay:admin:ban:"
	adminStrikesPrefix     = "relay:admin:strikes:"
	adminGlobalFailKey     = "relay:admin:global_fail"
	adminGlobalBanKey      = "relay:admin:global_ban"
	adminSessionTTL        = 24 * time.Hour
	adminFailWindow        = 15 * time.Minute
	adminGlobalFailWindow  = 10 * time.Minute
	adminGlobalMaxFailures = 20
	adminGlobalBanDuration = 15 * time.Minute
	maxAdminBodySize       = 256 << 10 // 256 KiB
)

// adminFailDelay adds friction on failed auth attempts; tests can override it to 0.
var adminFailDelay = 500 * time.Millisecond

// FederatedInstanceView represents a joined or unreachable federated instance in API responses.
type FederatedInstanceView struct {
	Domain          string `json:"domain"`
	Protocol        string `json:"protocol"` // subscriber | follower | both
	InboxURL        string `json:"inboxUrl,omitempty"`
	ActorID         string `json:"actorId,omitempty"`
	MutuallyFollow  bool   `json:"mutuallyFollow,omitempty"`
	Limited         bool   `json:"limited"`
	Status          string `json:"status"` // online | unknown | unreachable
	FailCount       int    `json:"failCount"`
	LastError       string `json:"lastError,omitempty"`
	FirstFailedAt   int64  `json:"firstFailedAt,omitempty"`
	LastFailedAt    int64  `json:"lastFailedAt,omitempty"`
	LastSuccessAt   int64  `json:"lastSuccessAt,omitempty"`
	LastCheckedAt   int64  `json:"lastCheckedAt,omitempty"`
	JoinedAt        int64  `json:"joinedAt,omitempty"`
	Software        string `json:"software,omitempty"`
	SoftwareVersion string `json:"softwareVersion,omitempty"`
	NodeName        string `json:"nodeName,omitempty"`
	IconURL         string `json:"iconUrl,omitempty"`
	HasFavicon      bool   `json:"hasFavicon,omitempty"`
	UserCount       *int64 `json:"userCount,omitempty"`
	PostCount       *int64 `json:"postCount,omitempty"`
	PeerCount       *int64 `json:"peerCount,omitempty"`
}

// RelayInfoView holds public relay identity metadata.
type RelayInfoView struct {
	ServiceName    string `json:"serviceName"`
	Domain         string `json:"domain"`
	Summary        string `json:"summary"`
	Icon           string `json:"icon,omitempty"`
	Image          string `json:"image,omitempty"`
	InboxURL       string `json:"inboxUrl"`
	ActorURL       string `json:"actorUrl"`
	Handle         string `json:"handle"`
	Webfinger      string `json:"webfinger"`
	Version        string `json:"version"`
	ManuallyAccept bool   `json:"manuallyAccept"`
}

// RelayStatsView holds summary counters for frontend display.
type RelayStatsView struct {
	TotalJoined int `json:"totalJoined"`
	Joined      int `json:"joined"`
	Unreachable int `json:"unreachable"`
	Blocked     int `json:"blocked"`
	Limited     int `json:"limited"`
	Pending     int `json:"pending"`
}

// PublicStatusResponse is returned by GET /api/public/status.
type PublicStatusResponse struct {
	Relay       RelayInfoView              `json:"relay"`
	Stats       RelayStatsView             `json:"stats"`
	Joined      []FederatedInstanceView    `json:"joined"`
	Unreachable []FederatedInstanceView    `json:"unreachable"`
	Blocked     []models.BlockedDomainMeta `json:"blocked"`
	GeneratedAt int64                      `json:"generatedAt"`
}

// RelayConfigView represents mutable relay flags.
type RelayConfigView struct {
	PersonOnly           bool   `json:"personOnly"`
	ManuallyAccept       bool   `json:"manuallyAccept"`
	UnreachableThreshold int    `json:"unreachableThreshold"`
	HealthCheckInterval  string `json:"healthCheckInterval"`
}

// AdminDashboardResponse is returned by GET <ADMIN_PATH>/api/dashboard.
type AdminDashboardResponse struct {
	Relay       RelayInfoView              `json:"relay"`
	Config      RelayConfigView            `json:"config"`
	Stats       RelayStatsView             `json:"stats"`
	Joined      []FederatedInstanceView    `json:"joined"`
	Unreachable []FederatedInstanceView    `json:"unreachable"`
	Blocked     []models.BlockedDomainMeta `json:"blocked"`
	Pending     []models.PendingFollow     `json:"pending"`
	Checking    bool                       `json:"checking"`
	GeneratedAt int64                      `json:"generatedAt"`
}

func setAdminSecurityHeaders(w http.ResponseWriter) {
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
}

func writeJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]interface{}{
		"error": msg,
	})
}

func decodeJSONBody(r *http.Request, dst interface{}) error {
	defer r.Body.Close()
	limited := http.MaxBytesReader(nil, r.Body, maxAdminBodySize)
	dec := json.NewDecoder(limited)
	return dec.Decode(dst)
}

func isAdminEnabled() bool {
	return GlobalConfig != nil && strings.TrimSpace(GlobalConfig.AdminPassword()) != "" && GlobalConfig.AdminPath() != ""
}

func adminCookiePath() string {
	if GlobalConfig != nil && GlobalConfig.AdminPath() != "" {
		return GlobalConfig.AdminPath()
	}
	return "/"
}

func constantTimePasswordMatch(provided, expected string) bool {
	if expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

// clientIP extracts the client IP safely. Proxy headers are only trusted when ADMIN_TRUST_PROXY=true.
func clientIP(r *http.Request) string {
	if GlobalConfig != nil && GlobalConfig.AdminTrustProxy() {
		if cfIP := strings.TrimSpace(r.Header.Get("CF-Connecting-IP")); cfIP != "" {
			if addr, err := netip.ParseAddr(cfIP); err == nil {
				return addr.Unmap().String()
			}
		}
		if realIP := strings.TrimSpace(r.Header.Get("X-Real-IP")); realIP != "" {
			if addr, err := netip.ParseAddr(realIP); err == nil {
				return addr.Unmap().String()
			}
		}
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			// Use the rightmost valid IP added by the trusted reverse proxy to prevent header spoofing.
			for i := len(parts) - 1; i >= 0; i-- {
				candidate := strings.TrimSpace(parts[i])
				if addr, err := netip.ParseAddr(candidate); err == nil {
					return addr.Unmap().String()
				}
			}
		}
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		if addr, err := netip.ParseAddr(host); err == nil {
			return addr.Unmap().String()
		}
		return host
	}
	if addr, err := netip.ParseAddr(strings.TrimSpace(r.RemoteAddr)); err == nil {
		return addr.Unmap().String()
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func isIPAllowedForAdmin(r *http.Request) bool {
	if GlobalConfig == nil {
		return false
	}
	allowed := GlobalConfig.AdminAllowedCIDRs()
	if len(allowed) == 0 {
		return true
	}
	ipStr := clientIP(r)
	addr, err := netip.ParseAddr(ipStr)
	if err != nil {
		return false
	}
	addr = addr.Unmap()
	for _, prefix := range allowed {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

// checkAuthBan checks both global distributed brute-force lockout and per-IP ban in Redis.
func checkAuthBan(ip string) (banned bool, retryAfter time.Duration, global bool) {
	if RelayState == nil || RelayState.RedisClient == nil {
		return false, 0, false
	}
	ctx := context.TODO()
	if ttl, err := RelayState.RedisClient.TTL(ctx, adminGlobalBanKey).Result(); err == nil && ttl > 0 {
		return true, ttl, true
	}
	if ttl, err := RelayState.RedisClient.TTL(ctx, adminBanPrefix+ip).Result(); err == nil && ttl > 0 {
		return true, ttl, false
	}
	return false, 0, false
}

func recordAuthFailure(ip string) (banned bool, banDur time.Duration, remaining int) {
	if RelayState == nil || RelayState.RedisClient == nil {
		return false, 0, 0
	}
	ctx := context.TODO()
	maxAttempts := 5
	baseBan := 30 * time.Minute
	if GlobalConfig != nil {
		maxAttempts = GlobalConfig.AdminMaxAttempts()
		baseBan = GlobalConfig.AdminBanDuration()
	}

	// Global distributed brute-force circuit breaker.
	gCount, err := RelayState.RedisClient.Incr(ctx, adminGlobalFailKey).Result()
	if err == nil {
		if gCount == 1 {
			RelayState.RedisClient.Expire(ctx, adminGlobalFailKey, adminGlobalFailWindow)
		}
		if gCount >= adminGlobalMaxFailures {
			RelayState.RedisClient.Set(ctx, adminGlobalBanKey, "1", adminGlobalBanDuration)
			RelayState.RedisClient.Del(ctx, adminGlobalFailKey)
			logrus.Warnf("Admin brute-force protection: global login circuit breaker triggered for %s", adminGlobalBanDuration)
		}
	}

	// Per-IP progressive ban.
	failKey := adminFailPrefix + ip
	fails, err := RelayState.RedisClient.Incr(ctx, failKey).Result()
	if err != nil {
		return false, 0, 0
	}
	if fails == 1 {
		RelayState.RedisClient.Expire(ctx, failKey, adminFailWindow)
	}

	if int(fails) >= maxAttempts {
		strikesKey := adminStrikesPrefix + ip
		strikes, _ := RelayState.RedisClient.Incr(ctx, strikesKey).Result()
		RelayState.RedisClient.Expire(ctx, strikesKey, 24*time.Hour)

		dur := baseBan
		switch {
		case strikes >= 3:
			dur = 24 * time.Hour
			if baseBan*48 > dur {
				dur = baseBan * 48
			}
		case strikes == 2:
			dur = baseBan * 4
		}

		RelayState.RedisClient.Set(ctx, adminBanPrefix+ip, strconv.FormatInt(strikes, 10), dur)
		RelayState.RedisClient.Del(ctx, failKey)
		logrus.Warnf("Admin brute-force protection: banned IP %s for %s (strike=%d)", ip, dur, strikes)
		return true, dur, 0
	}

	rem := maxAttempts - int(fails)
	if rem < 0 {
		rem = 0
	}
	return false, 0, rem
}

func resetAuthFailure(ip string) {
	if RelayState == nil || RelayState.RedisClient == nil {
		return
	}
	RelayState.RedisClient.Del(context.TODO(), adminFailPrefix+ip)
}

func sleepAuthFailDelay(ctx context.Context) {
	if adminFailDelay <= 0 {
		return
	}
	timer := time.NewTimer(adminFailDelay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
	case <-timer.C:
	}
}

func writeBannedResponse(w http.ResponseWriter, retryAfter time.Duration, global bool) {
	secs := int(retryAfter.Seconds())
	if secs < 1 {
		secs = 1
	}
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	msg := fmt.Sprintf("失败次数过多，该 IP 已被临时封禁，请 %d 秒后再试", secs)
	if global {
		msg = fmt.Sprintf("检测到高频异常登录尝试，管理入口已临时锁定，请 %d 秒后再试", secs)
	}
	writeJSON(w, http.StatusTooManyRequests, map[string]interface{}{
		"error":      msg,
		"banned":     true,
		"retryAfter": secs,
	})
}

func isRequestAuthenticated(r *http.Request) (authenticated bool, invalidBearer bool) {
	if !isAdminEnabled() {
		return false, false
	}

	if authHeader := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		token := strings.TrimSpace(authHeader[7:])
		if constantTimePasswordMatch(token, GlobalConfig.AdminPassword()) {
			return true, false
		}
		return false, true
	}

	cookie, err := r.Cookie(adminSessionCookieName)
	if err != nil || cookie.Value == "" {
		return false, false
	}
	if RelayState == nil || RelayState.RedisClient == nil {
		return false, false
	}
	exists, err := RelayState.RedisClient.Exists(context.TODO(), adminSessionPrefix+cookie.Value).Result()
	return err == nil && exists == 1, false
}

func requireAdminAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		setAdminSecurityHeaders(w)
		if !isAdminEnabled() {
			http.NotFound(w, r)
			return
		}
		if !isIPAllowedForAdmin(r) {
			logrus.Warnf("Admin IP allowlist blocked request from %s to %s", clientIP(r), r.URL.Path)
			http.NotFound(w, r)
			return
		}

		ip := clientIP(r)
		if banned, ttl, global := checkAuthBan(ip); banned {
			writeBannedResponse(w, ttl, global)
			return
		}

		ok, invalidBearer := isRequestAuthenticated(r)
		if !ok {
			if invalidBearer {
				sleepAuthFailDelay(r.Context())
				banned, dur, _ := recordAuthFailure(ip)
				if banned {
					writeBannedResponse(w, dur, false)
					return
				}
			}
			writeError(w, http.StatusUnauthorized, "未登录或登录状态已过期")
			return
		}
		next(w, r)
	}
}

func generateSessionToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// handleRootRouter dispatches /, hidden admin routes, and decoy /admin probe protection.
func handleRootRouter(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	if path == "/" {
		handlePublicPage(w, r)
		return
	}

	if isAdminEnabled() {
		prefix := GlobalConfig.AdminPath()
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			handleHiddenAdminRouter(w, r, prefix)
			return
		}
	}

	// Stealth-block scanners probing common admin endpoints.
	if path == "/admin" || strings.HasPrefix(path, "/admin/") || strings.HasPrefix(path, "/api/admin") {
		logrus.Warnf("Blocked probe to decoy admin path %s from %s", path, clientIP(r))
	}
	http.NotFound(w, r)
}

func handleHiddenAdminRouter(w http.ResponseWriter, r *http.Request, prefix string) {
	setAdminSecurityHeaders(w)
	if !isIPAllowedForAdmin(r) {
		logrus.Warnf("Admin IP allowlist blocked request from %s to %s", clientIP(r), r.URL.Path)
		http.NotFound(w, r)
		return
	}

	subPath := strings.TrimPrefix(r.URL.Path, prefix)
	switch subPath {
	case "", "/":
		handleAdminPage(w, r)
	case "/admin.js":
		handleAdminScript(w, r)
	case "/api/auth/status":
		handleAdminAuthStatus(w, r)
	case "/api/login":
		handleAdminLogin(w, r)
	case "/api/logout":
		handleAdminLogout(w, r)
	case "/api/dashboard":
		requireAdminAuth(handleAdminDashboard)(w, r)
	case "/api/health/check":
		requireAdminAuth(handleAdminHealthCheck)(w, r)
	case "/api/domains/delete":
		requireAdminAuth(handleAdminDomainsDelete)(w, r)
	case "/api/domains/prune-unreachable":
		requireAdminAuth(handleAdminPruneUnreachable)(w, r)
	case "/api/domains/block":
		requireAdminAuth(handleAdminDomainBlock)(w, r)
	case "/api/domains/unblock":
		requireAdminAuth(handleAdminDomainUnblock)(w, r)
	case "/api/domains/limit":
		requireAdminAuth(handleAdminDomainLimit)(w, r)
	case "/api/pending/accept":
		requireAdminAuth(handleAdminPendingAccept)(w, r)
	case "/api/pending/accept-all":
		requireAdminAuth(handleAdminPendingAcceptAll)(w, r)
	case "/api/pending/reject":
		requireAdminAuth(handleAdminPendingReject)(w, r)
	case "/api/config":
		requireAdminAuth(handleAdminConfigUpdate)(w, r)
	default:
		http.NotFound(w, r)
	}
}

func applyDefaultJoinPolicy(globalConfig *models.RelayConfig) {
	if globalConfig == nil || RelayState == nil || RelayState.RedisClient == nil {
		return
	}
	if !globalConfig.HasManuallyAcceptDefault() {
		return
	}
	exists, err := RelayState.RedisClient.HExists(context.TODO(), "relay:config", "manually_accept").Result()
	if err == nil && !exists {
		RelayState.SetConfig(models.ManuallyAccept, globalConfig.ManuallyAcceptDefault())
	}
}

func buildRelayInfo() RelayInfoView {
	domainHost := ""
	baseURL := ""
	serviceName := "Activity-Relay"
	summary := ""
	icon := ""
	image := ""
	manuallyAccept := false
	if GlobalConfig != nil {
		if GlobalConfig.ServerHostname() != nil {
			domainHost = GlobalConfig.ServerHostname().Host
			baseURL = GlobalConfig.ServerHostname().String()
		}
		if GlobalConfig.ServerServiceName() != "" {
			serviceName = GlobalConfig.ServerServiceName()
		}
		summary = GlobalConfig.ServiceSummary()
		icon = GlobalConfig.ServiceIconURL()
		image = GlobalConfig.ServiceImageURL()
	}
	if RelayState != nil {
		manuallyAccept = RelayState.IsManuallyAccept()
	}
	username := RelayActor.PreferredUsername
	if username == "" {
		username = "relay"
	}
	handle := ""
	webfinger := ""
	if domainHost != "" {
		handle = "@" + username + "@" + domainHost
		webfinger = "acct:" + username + "@" + domainHost
	}
	return RelayInfoView{
		ServiceName:    serviceName,
		Domain:         domainHost,
		Summary:        summary,
		Icon:           icon,
		Image:          image,
		InboxURL:       baseURL + "/inbox",
		ActorURL:       baseURL + "/actor",
		Handle:         handle,
		Webfinger:      webfinger,
		Version:        version,
		ManuallyAccept: manuallyAccept,
	}
}

func buildFederatedLists(includeInternal bool) (joined []FederatedInstanceView, unreachable []FederatedInstanceView, limitedCount int) {
	subscribers := RelayState.SubscribersSnapshot()
	followers := RelayState.FollowersSnapshot()
	limitedSet := make(map[string]bool)
	for _, d := range RelayState.LimitedDomainsSnapshot() {
		limitedSet[d] = true
	}

	merged := make(map[string]*FederatedInstanceView)
	for _, sub := range subscribers {
		v := &FederatedInstanceView{
			Domain:   sub.Domain,
			Protocol: "subscriber",
			Limited:  limitedSet[sub.Domain],
			Status:   models.HealthStatusUnknown,
		}
		if includeInternal {
			v.InboxURL = sub.InboxURL
			v.ActorID = sub.ActorID
		}
		merged[sub.Domain] = v
	}
	for _, fol := range followers {
		if existing, ok := merged[fol.Domain]; ok {
			existing.Protocol = "both"
			existing.MutuallyFollow = fol.MutuallyFollow
			if includeInternal {
				if existing.InboxURL == "" {
					existing.InboxURL = fol.InboxURL
				}
				if existing.ActorID == "" {
					existing.ActorID = fol.ActorID
				}
			}
		} else {
			v := &FederatedInstanceView{
				Domain:         fol.Domain,
				Protocol:       "follower",
				MutuallyFollow: fol.MutuallyFollow,
				Limited:        limitedSet[fol.Domain],
				Status:         models.HealthStatusUnknown,
			}
			if includeInternal {
				v.InboxURL = fol.InboxURL
				v.ActorID = fol.ActorID
			}
			merged[fol.Domain] = v
		}
	}

	domains := make([]string, 0, len(merged))
	for d := range merged {
		domains = append(domains, d)
	}
	healthMap, _ := models.LoadInstanceHealthMap(RelayState.RedisClient, domains)

	joined = make([]FederatedInstanceView, 0, len(domains))
	unreachable = make([]FederatedInstanceView, 0)

	for _, d := range domains {
		item := merged[d]
		if h, ok := healthMap[d]; ok {
			item.Status = h.Status
			item.FailCount = h.FailCount
			item.LastError = h.LastError
			item.FirstFailedAt = h.FirstFailedAt
			item.LastFailedAt = h.LastFailedAt
			item.LastSuccessAt = h.LastSuccessAt
			item.LastCheckedAt = h.LastCheckedAt
			item.JoinedAt = h.JoinedAt
			item.Software = h.Software
			item.SoftwareVersion = h.SoftwareVersion
			item.NodeName = h.NodeName
			item.IconURL = h.IconURL
			item.HasFavicon = h.HasFavicon
			item.UserCount = h.UserCount
			item.PostCount = h.PostCount
			item.PeerCount = h.PeerCount
		}
		if item.Status == models.HealthStatusUnreachable {
			unreachable = append(unreachable, *item)
		} else {
			joined = append(joined, *item)
		}
	}

	sort.Slice(joined, func(i, j int) bool {
		return joined[i].Domain < joined[j].Domain
	})
	sort.Slice(unreachable, func(i, j int) bool {
		if unreachable[i].FailCount != unreachable[j].FailCount {
			return unreachable[i].FailCount > unreachable[j].FailCount
		}
		return unreachable[i].Domain < unreachable[j].Domain
	})

	return joined, unreachable, len(limitedSet)
}

func handlePublicStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	joined, unreachable, limitedCount := buildFederatedLists(false)
	blocked, err := RelayState.LoadBlockedDomainsWithMeta()
	if err != nil {
		logrus.Error("Failed to load blocked domains: ", err)
		blocked = []models.BlockedDomainMeta{}
	}
	sort.Slice(blocked, func(i, j int) bool {
		if blocked[i].BlockedAt != blocked[j].BlockedAt {
			return blocked[i].BlockedAt > blocked[j].BlockedAt
		}
		return blocked[i].Domain < blocked[j].Domain
	})

	resp := PublicStatusResponse{
		Relay: buildRelayInfo(),
		Stats: RelayStatsView{
			TotalJoined: len(joined) + len(unreachable),
			Joined:      len(joined),
			Unreachable: len(unreachable),
			Blocked:     len(blocked),
			Limited:     limitedCount,
		},
		Joined:      joined,
		Unreachable: unreachable,
		Blocked:     blocked,
		GeneratedAt: time.Now().Unix(),
	}
	writeJSON(w, http.StatusOK, resp)
}

func handlePublicFavicon(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	domain := models.NormalizeDomain(r.URL.Query().Get("domain"))
	if domain == "" || RelayState == nil || RelayState.RedisClient == nil {
		http.NotFound(w, r)
		return
	}
	// Only serve favicons for domains currently joined to this relay (never an open proxy).
	if RelayState.SelectSubscriber(domain) == nil && RelayState.SelectFollower(domain) == nil {
		http.NotFound(w, r)
		return
	}
	ct, data, found := models.LoadInstanceFavicon(RelayState.RedisClient, domain)
	if !found {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; sandbox")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=3600")
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(data)
	}
}

func handleAdminAuthStatus(w http.ResponseWriter, r *http.Request) {
	setAdminSecurityHeaders(w)
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !isAdminEnabled() {
		http.NotFound(w, r)
		return
	}
	ip := clientIP(r)
	banned, ttl, global := checkAuthBan(ip)
	authed, _ := isRequestAuthenticated(r)
	if banned {
		authed = false
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"enabled":       true,
		"authenticated": authed,
		"banned":        banned,
		"globalBan":     global,
		"retryAfter":    int(ttl.Seconds()),
		"relay":         buildRelayInfo(),
	})
}

func handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	setAdminSecurityHeaders(w)
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !isAdminEnabled() {
		http.NotFound(w, r)
		return
	}

	ip := clientIP(r)
	if banned, ttl, global := checkAuthBan(ip); banned {
		writeBannedResponse(w, ttl, global)
		return
	}

	var req struct {
		Password string `json:"password"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}

	if !constantTimePasswordMatch(req.Password, GlobalConfig.AdminPassword()) {
		sleepAuthFailDelay(r.Context())
		banned, dur, remaining := recordAuthFailure(ip)
		if banned {
			writeBannedResponse(w, dur, false)
			return
		}
		writeJSON(w, http.StatusUnauthorized, map[string]interface{}{
			"error":             fmt.Sprintf("管理员密码错误（剩余可尝试 %d 次）", remaining),
			"remainingAttempts": remaining,
		})
		return
	}

	resetAuthFailure(ip)
	token, err := generateSessionToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}

	if err := RelayState.RedisClient.Set(context.TODO(), adminSessionPrefix+token, "1", adminSessionTTL).Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存会话失败")
		return
	}

	isSecure := r.TLS != nil || (GlobalConfig.AdminTrustProxy() && strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https"))
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    token,
		Path:     adminCookiePath(),
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   int(adminSessionTTL.Seconds()),
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok": true,
	})
}

func handleAdminLogout(w http.ResponseWriter, r *http.Request) {
	setAdminSecurityHeaders(w)
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if cookie, err := r.Cookie(adminSessionCookieName); err == nil && cookie.Value != "" {
		if RelayState != nil && RelayState.RedisClient != nil {
			RelayState.RedisClient.Del(context.TODO(), adminSessionPrefix+cookie.Value)
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    "",
		Path:     adminCookiePath(),
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	joined, unreachable, limitedCount := buildFederatedLists(true)
	blocked, err := RelayState.LoadBlockedDomainsWithMeta()
	if err != nil {
		logrus.Error("Failed to load blocked domains: ", err)
		blocked = []models.BlockedDomainMeta{}
	}
	sort.Slice(blocked, func(i, j int) bool {
		if blocked[i].BlockedAt != blocked[j].BlockedAt {
			return blocked[i].BlockedAt > blocked[j].BlockedAt
		}
		return blocked[i].Domain < blocked[j].Domain
	})

	pending, err := RelayState.ListPendingFollows()
	if err != nil {
		logrus.Error("Failed to load pending follows: ", err)
		pending = []models.PendingFollow{}
	}

	intervalStr := effectiveHealthCheckIntervalString()
	threshold := 3
	if GlobalConfig != nil {
		threshold = GlobalConfig.UnreachableThreshold()
	}

	resp := AdminDashboardResponse{
		Relay: buildRelayInfo(),
		Config: RelayConfigView{
			PersonOnly:           RelayState.IsPersonOnly(),
			ManuallyAccept:       RelayState.IsManuallyAccept(),
			UnreachableThreshold: threshold,
			HealthCheckInterval:  intervalStr,
		},
		Stats: RelayStatsView{
			TotalJoined: len(joined) + len(unreachable),
			Joined:      len(joined),
			Unreachable: len(unreachable),
			Blocked:     len(blocked),
			Limited:     limitedCount,
			Pending:     len(pending),
		},
		Joined:      joined,
		Unreachable: unreachable,
		Blocked:     blocked,
		Pending:     pending,
		Checking:    healthCheckRunning.Load(),
		GeneratedAt: time.Now().Unix(),
	}
	writeJSON(w, http.StatusOK, resp)
}

func handleAdminHealthCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Domain string `json:"domain"`
	}
	_ = decodeJSONBody(r, &req)

	domain := models.NormalizeDomain(req.Domain)
	if domain != "" {
		health, err := CheckSingleInstance(r.Context(), domain)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"ok":     true,
			"health": health,
		})
		return
	}

	summary, err := CheckAllInstances(r.Context())
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      true,
		"summary": summary,
	})
}

func handleAdminDomainsDelete(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Domain     string   `json:"domain"`
		Domains    []string `json:"domains"`
		SendReject bool     `json:"sendReject"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}

	targets := make([]string, 0, len(req.Domains)+1)
	if req.Domain != "" {
		targets = append(targets, req.Domain)
	}
	targets = append(targets, req.Domains...)

	if len(targets) == 0 {
		writeError(w, http.StatusBadRequest, "请提供要删除的域名")
		return
	}

	deleted := make([]string, 0, len(targets))
	seen := make(map[string]bool)
	for _, raw := range targets {
		d := models.NormalizeDomain(raw)
		if d == "" || seen[d] {
			continue
		}
		seen[d] = true
		if removeDomain(d, req.SendReject) {
			deleted = append(deleted, d)
			logrus.Infof("Admin deleted federated domain: %s (sendReject=%v)", d, req.SendReject)
		}
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      true,
		"deleted": deleted,
		"count":   len(deleted),
	})
}

func handleAdminPruneUnreachable(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		SendReject bool `json:"sendReject"`
	}
	_ = decodeJSONBody(r, &req)

	_, unreachable, _ := buildFederatedLists(true)
	deleted := make([]string, 0, len(unreachable))
	for _, item := range unreachable {
		if removeDomain(item.Domain, req.SendReject) {
			deleted = append(deleted, item.Domain)
		}
	}
	logrus.Infof("Admin pruned %d unreachable federated domains", len(deleted))

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      true,
		"deleted": deleted,
		"count":   len(deleted),
	})
}

func handleAdminDomainBlock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Domain     string `json:"domain"`
		Reason     string `json:"reason"`
		SendReject *bool  `json:"sendReject"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}

	domain := models.NormalizeDomain(req.Domain)
	if domain == "" || !strings.Contains(domain, ".") {
		writeError(w, http.StatusBadRequest, "请输入有效的联邦域名，例如 bad.example.com")
		return
	}

	sendReject := true
	if req.SendReject != nil {
		sendReject = *req.SendReject
	}

	blockDomain(domain, req.Reason, sendReject)
	logrus.Infof("Admin blocked federated domain: %s (reason=%q)", domain, req.Reason)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":     true,
		"domain": domain,
	})
}

func handleAdminDomainUnblock(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Domain string `json:"domain"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}

	domain := models.NormalizeDomain(req.Domain)
	if domain == "" {
		writeError(w, http.StatusBadRequest, "请提供要解除拉黑的域名")
		return
	}

	RelayState.SetBlockedDomain(domain, false)
	logrus.Infof("Admin unblocked federated domain: %s", domain)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":     true,
		"domain": domain,
	})
}

func handleAdminDomainLimit(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Domain  string `json:"domain"`
		Limited bool   `json:"limited"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}

	domain := models.NormalizeDomain(req.Domain)
	if domain == "" {
		writeError(w, http.StatusBadRequest, "请提供目标域名")
		return
	}

	RelayState.SetLimitedDomain(domain, req.Limited)
	logrus.Infof("Admin set limited=%v for domain: %s", req.Limited, domain)

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":      true,
		"domain":  domain,
		"limited": req.Limited,
	})
}

func handleAdminPendingAccept(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Domain string `json:"domain"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}
	if err := respondPendingFollow(req.Domain, "Accept"); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func handleAdminPendingAcceptAll(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	pending, err := RelayState.ListPendingFollows()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	accepted := make([]string, 0, len(pending))
	for _, item := range pending {
		if err := respondPendingFollow(item.Domain, "Accept"); err == nil {
			accepted = append(accepted, item.Domain)
		}
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":       true,
		"accepted": accepted,
		"count":    len(accepted),
	})
}

func handleAdminPendingReject(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		Domain string `json:"domain"`
		Block  bool   `json:"block"`
		Reason string `json:"reason"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}
	if err := respondPendingFollow(req.Domain, "Reject"); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if req.Block {
		blockDomain(req.Domain, req.Reason, false)
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true})
}

func handleAdminConfigUpdate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}

	var req struct {
		PersonOnly          *bool   `json:"personOnly"`
		ManuallyAccept      *bool   `json:"manuallyAccept"`
		HealthCheckInterval *string `json:"healthCheckInterval"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}

	if req.HealthCheckInterval != nil {
		_, canonical, err := ParseHealthCheckInterval(*req.HealthCheckInterval)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		RelayState.SetHealthCheckInterval(canonical)
		NotifyHealthCheckIntervalChanged()
	}
	if req.PersonOnly != nil {
		RelayState.SetConfig(models.PersonOnly, *req.PersonOnly)
	}
	if req.ManuallyAccept != nil {
		RelayState.SetConfig(models.ManuallyAccept, *req.ManuallyAccept)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":                  true,
		"personOnly":          RelayState.IsPersonOnly(),
		"manuallyAccept":      RelayState.IsManuallyAccept(),
		"healthCheckInterval": effectiveHealthCheckIntervalString(),
	})
}
