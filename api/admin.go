package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yukimochi/Activity-Relay/models"
)

const (
	adminSessionCookieName = "relay_admin_session"
	adminSessionPrefix     = "relay:admin:session:"
	adminSessionTTL        = 24 * time.Hour
	maxAdminBodySize       = 256 << 10 // 256 KiB
)

type loginAttempt struct {
	count   int
	resetAt time.Time
}

var (
	loginRateMu    sync.Mutex
	loginRateState = make(map[string]*loginAttempt)
)

// FederatedInstanceView represents a joined or unreachable federated instance in API responses.
type FederatedInstanceView struct {
	Domain         string `json:"domain"`
	Protocol       string `json:"protocol"` // subscriber | follower | both
	InboxURL       string `json:"inboxUrl,omitempty"`
	ActorID        string `json:"actorId,omitempty"`
	MutuallyFollow bool   `json:"mutuallyFollow,omitempty"`
	Limited        bool   `json:"limited"`
	Status         string `json:"status"` // online | unknown | unreachable
	FailCount      int    `json:"failCount"`
	LastError      string `json:"lastError,omitempty"`
	FirstFailedAt  int64  `json:"firstFailedAt,omitempty"`
	LastFailedAt   int64  `json:"lastFailedAt,omitempty"`
	LastSuccessAt  int64  `json:"lastSuccessAt,omitempty"`
	LastCheckedAt  int64  `json:"lastCheckedAt,omitempty"`
}

// RelayInfoView holds public relay identity metadata.
type RelayInfoView struct {
	ServiceName string `json:"serviceName"`
	Domain      string `json:"domain"`
	Summary     string `json:"summary"`
	Icon        string `json:"icon,omitempty"`
	Image       string `json:"image,omitempty"`
	InboxURL    string `json:"inboxUrl"`
	ActorURL    string `json:"actorUrl"`
	Version     string `json:"version"`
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

// AdminDashboardResponse is returned by GET /api/admin/dashboard.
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
	return GlobalConfig != nil && strings.TrimSpace(GlobalConfig.AdminPassword()) != ""
}

func constantTimePasswordMatch(provided, expected string) bool {
	if expected == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(provided), []byte(expected)) == 1
}

func isRequestAuthenticated(r *http.Request) bool {
	if !isAdminEnabled() {
		return false
	}

	if authHeader := strings.TrimSpace(r.Header.Get("Authorization")); strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		token := strings.TrimSpace(authHeader[7:])
		if constantTimePasswordMatch(token, GlobalConfig.AdminPassword()) {
			return true
		}
	}

	cookie, err := r.Cookie(adminSessionCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	if RelayState == nil || RelayState.RedisClient == nil {
		return false
	}
	exists, err := RelayState.RedisClient.Exists(context.TODO(), adminSessionPrefix+cookie.Value).Result()
	return err == nil && exists == 1
}

func requireAdminAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !isAdminEnabled() {
			writeError(w, http.StatusServiceUnavailable, "管理面板未启用，请在配置文件或环境变量中设置 ADMIN_PASSWORD")
			return
		}
		if !isRequestAuthenticated(r) {
			writeError(w, http.StatusUnauthorized, "未登录或登录状态已过期")
			return
		}
		next(w, r)
	}
}

func clientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[0]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil && host != "" {
		return host
	}
	return r.RemoteAddr
}

func checkLoginRateLimit(ip string) bool {
	loginRateMu.Lock()
	defer loginRateMu.Unlock()

	now := time.Now()
	entry, ok := loginRateState[ip]
	if !ok || now.After(entry.resetAt) {
		return true
	}
	return entry.count < 10
}

func recordLoginFailure(ip string) {
	loginRateMu.Lock()
	defer loginRateMu.Unlock()

	now := time.Now()
	entry, ok := loginRateState[ip]
	if !ok || now.After(entry.resetAt) {
		loginRateState[ip] = &loginAttempt{count: 1, resetAt: now.Add(5 * time.Minute)}
		return
	}
	entry.count++
}

func resetLoginFailure(ip string) {
	loginRateMu.Lock()
	defer loginRateMu.Unlock()
	delete(loginRateState, ip)
}

func generateSessionToken() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

func buildRelayInfo() RelayInfoView {
	domainHost := ""
	baseURL := ""
	serviceName := "Activity-Relay"
	summary := ""
	icon := ""
	image := ""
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
	return RelayInfoView{
		ServiceName: serviceName,
		Domain:      domainHost,
		Summary:     summary,
		Icon:        icon,
		Image:       image,
		InboxURL:    baseURL + "/inbox",
		ActorURL:    baseURL + "/actor",
		Version:     version,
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

func handleAdminAuthStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"enabled":       isAdminEnabled(),
		"authenticated": isRequestAuthenticated(r),
		"relay":         buildRelayInfo(),
	})
}

func handleAdminLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if !isAdminEnabled() {
		writeError(w, http.StatusServiceUnavailable, "管理面板未启用，请先配置 ADMIN_PASSWORD")
		return
	}

	ip := clientIP(r)
	if !checkLoginRateLimit(ip) {
		writeError(w, http.StatusTooManyRequests, "登录尝试过于频繁，请 5 分钟后再试")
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
		recordLoginFailure(ip)
		writeError(w, http.StatusUnauthorized, "管理员密码错误")
		return
	}

	resetLoginFailure(ip)
	token, err := generateSessionToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "创建会话失败")
		return
	}

	if err := RelayState.RedisClient.Set(context.TODO(), adminSessionPrefix+token, "1", adminSessionTTL).Err(); err != nil {
		writeError(w, http.StatusInternalServerError, "保存会话失败")
		return
	}

	isSecure := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     adminSessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(adminSessionTTL.Seconds()),
	})

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok": true,
	})
}

func handleAdminLogout(w http.ResponseWriter, r *http.Request) {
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
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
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

	intervalStr := "disabled"
	threshold := 3
	if GlobalConfig != nil {
		threshold = GlobalConfig.UnreachableThreshold()
		if GlobalConfig.HealthCheckInterval() > 0 {
			intervalStr = GlobalConfig.HealthCheckInterval().String()
		}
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
		PersonOnly     *bool `json:"personOnly"`
		ManuallyAccept *bool `json:"manuallyAccept"`
	}
	if err := decodeJSONBody(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "请求格式无效")
		return
	}

	if req.PersonOnly != nil {
		RelayState.SetConfig(models.PersonOnly, *req.PersonOnly)
	}
	if req.ManuallyAccept != nil {
		RelayState.SetConfig(models.ManuallyAccept, *req.ManuallyAccept)
	}

	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":             true,
		"personOnly":     RelayState.IsPersonOnly(),
		"manuallyAccept": RelayState.IsManuallyAccept(),
	})
}
