package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yukimochi/Activity-Relay/models"
)

const (
	maxMetaBodySize    = 512 << 10 // 512 KiB
	maxHTMLHeadSize    = 128 << 10 // 128 KiB
	maxFaviconBodySize = 128 << 10 // 128 KiB
)

var (
	reLinkTag  = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	reLinkAttr = regexp.MustCompile(`(?is)([a-zA-Z0-9_-]+)\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>` + "`" + `]+))`)
)

var (
	healthCheckClient  *http.Client
	healthCheckScheme  = "https"
	healthCheckRunning atomic.Bool
	healthReloadCh     = make(chan struct{}, 1)
)

// HealthCheckSummary describes the outcome of a health check run.
type HealthCheckSummary struct {
	Total       int   `json:"total"`
	Online      int   `json:"online"`
	Unreachable int   `json:"unreachable"`
	CheckedAt   int64 `json:"checkedAt"`
}

func getHealthCheckClient() *http.Client {
	if healthCheckClient != nil {
		return healthCheckClient
	}
	if GlobalConfig != nil {
		return GlobalConfig.OutboundHTTPClient(8 * time.Second)
	}
	return (&models.RelayConfig{}).OutboundHTTPClient(8 * time.Second)
}

func healthCheckUserAgent() string {
	if GlobalConfig != nil {
		return fmt.Sprintf("%s (golang net/http; Activity-Relay %s; %s)", GlobalConfig.ServerServiceName(), version, GlobalConfig.ServerHostname().Host)
	}
	return "Activity-Relay HealthCheck"
}

func fetchProbeBodyLimit(ctx context.Context, method string, targetURL string, accept string, reqBody []byte, maxBytes int64, maxRedirects int) (int, string, []byte, error) {
	currentURL := targetURL
	for hop := 0; hop <= maxRedirects; hop++ {
		var bodyReader io.Reader
		if len(reqBody) > 0 {
			bodyReader = bytes.NewReader(reqBody)
		}
		req, err := http.NewRequestWithContext(ctx, method, currentURL, bodyReader)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("User-Agent", healthCheckUserAgent())
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		if len(reqBody) > 0 {
			req.Header.Set("Content-Type", "application/json")
		}

		resp, err := getHealthCheckClient().Do(req)
		if err != nil {
			return 0, "", nil, err
		}

		if resp.StatusCode >= 300 && resp.StatusCode < 400 && hop < maxRedirects {
			loc := strings.TrimSpace(resp.Header.Get("Location"))
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			if loc == "" {
				return resp.StatusCode, "", nil, nil
			}
			baseU, err1 := url.Parse(currentURL)
			locU, err2 := url.Parse(loc)
			if err1 != nil || err2 != nil {
				return resp.StatusCode, "", nil, nil
			}
			nextU := baseU.ResolveReference(locU)
			if nextU.Scheme != "http" && nextU.Scheme != "https" {
				return resp.StatusCode, "", nil, nil
			}
			currentURL = nextU.String()
			// Switch POST to GET on 301/302/303 if redirected
			if method == http.MethodPost && (resp.StatusCode == 301 || resp.StatusCode == 302 || resp.StatusCode == 303) {
				method = http.MethodGet
				reqBody = nil
			}
			continue
		}

		data, _ := io.ReadAll(io.LimitReader(resp.Body, maxBytes))
		ct := resp.Header.Get("Content-Type")
		resp.Body.Close()
		return resp.StatusCode, ct, data, nil
	}
	return 0, "", nil, errors.New("too many redirects")
}

func fetchProbeBody(ctx context.Context, method string, targetURL string, accept string, reqBody []byte) (int, []byte, error) {
	code, _, data, err := fetchProbeBodyLimit(ctx, method, targetURL, accept, reqBody, maxMetaBodySize, 2)
	return code, data, err
}

func probeURL(ctx context.Context, targetURL string, accept string) (bool, string) {
	code, _, err := fetchProbeBody(ctx, http.MethodGet, targetURL, accept, nil)
	if err != nil {
		return false, err.Error()
	}
	if code >= 200 && code < 400 {
		return true, ""
	}
	return false, fmt.Sprintf("HTTP %d %s", code, http.StatusText(code))
}

func isMisskeyFamily(software string) bool {
	switch strings.ToLower(strings.TrimSpace(software)) {
	case "misskey", "sharkey", "firefish", "calckey", "foundkey", "cherrypick", "iceshrimp":
		return true
	default:
		return false
	}
}

func selectNodeinfoHref(wellKnownBody []byte) string {
	var wk struct {
		Links []struct {
			Rel  string `json:"rel"`
			Href string `json:"href"`
		} `json:"links"`
	}
	if err := json.Unmarshal(wellKnownBody, &wk); err != nil {
		return ""
	}
	fallback := ""
	for _, link := range wk.Links {
		if link.Href == "" {
			continue
		}
		if strings.Contains(link.Rel, "schema/2.1") {
			return link.Href
		}
		if strings.Contains(link.Rel, "schema/2.0") && fallback == "" {
			fallback = link.Href
		}
	}
	return fallback
}

func parseNodeinfoIntoMeta(data []byte, meta *models.InstanceMeta) {
	var ni struct {
		Software struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"software"`
		Usage struct {
			Users struct {
				Total *int64 `json:"total"`
			} `json:"users"`
			LocalPosts *int64 `json:"localPosts"`
		} `json:"usage"`
		Metadata struct {
			NodeName string `json:"nodeName"`
		} `json:"metadata"`
	}
	if err := json.Unmarshal(data, &ni); err != nil {
		return
	}
	if ni.Software.Name != "" {
		meta.Software = strings.TrimSpace(ni.Software.Name)
	}
	if ni.Software.Version != "" {
		meta.SoftwareVersion = strings.TrimSpace(ni.Software.Version)
	}
	if ni.Metadata.NodeName != "" {
		meta.NodeName = strings.TrimSpace(ni.Metadata.NodeName)
	}
	if ni.Usage.Users.Total != nil && *ni.Usage.Users.Total >= 0 {
		v := *ni.Usage.Users.Total
		meta.UserCount = &v
	}
	if ni.Usage.LocalPosts != nil && *ni.Usage.LocalPosts >= 0 {
		v := *ni.Usage.LocalPosts
		meta.PostCount = &v
	}
}

func enrichFromMastodonInstanceAPI(ctx context.Context, base string, meta *models.InstanceMeta) bool {
	code, data, err := fetchProbeBody(ctx, http.MethodGet, base+"/api/v1/instance", "application/json", nil)
	if err != nil || code < 200 || code >= 300 || len(data) == 0 {
		return false
	}
	var inst struct {
		Title   string `json:"title"`
		Version string `json:"version"`
		Stats   struct {
			UserCount   *int64 `json:"user_count"`
			StatusCount *int64 `json:"status_count"`
			DomainCount *int64 `json:"domain_count"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(data, &inst); err != nil {
		return false
	}
	if meta.NodeName == "" && inst.Title != "" {
		meta.NodeName = strings.TrimSpace(inst.Title)
	}
	if meta.SoftwareVersion == "" && inst.Version != "" {
		meta.SoftwareVersion = strings.TrimSpace(inst.Version)
	}
	if meta.UserCount == nil && inst.Stats.UserCount != nil && *inst.Stats.UserCount >= 0 {
		v := *inst.Stats.UserCount
		meta.UserCount = &v
	}
	if meta.PostCount == nil && inst.Stats.StatusCount != nil && *inst.Stats.StatusCount >= 0 {
		v := *inst.Stats.StatusCount
		meta.PostCount = &v
	}
	if inst.Stats.DomainCount != nil && *inst.Stats.DomainCount >= 0 {
		v := *inst.Stats.DomainCount
		meta.PeerCount = &v
		return true
	}
	return inst.Version != "" || inst.Stats.UserCount != nil
}

func enrichFromMisskeyStatsAPI(ctx context.Context, base string, meta *models.InstanceMeta) bool {
	code, data, err := fetchProbeBody(ctx, http.MethodPost, base+"/api/stats", "application/json", []byte("{}"))
	if err != nil || code < 200 || code >= 300 || len(data) == 0 {
		return false
	}
	var stats struct {
		Instances          *int64 `json:"instances"`
		OriginalUsersCount *int64 `json:"originalUsersCount"`
		OriginalNotesCount *int64 `json:"originalNotesCount"`
	}
	if err := json.Unmarshal(data, &stats); err != nil {
		return false
	}
	if meta.UserCount == nil && stats.OriginalUsersCount != nil && *stats.OriginalUsersCount >= 0 {
		v := *stats.OriginalUsersCount
		meta.UserCount = &v
	}
	if meta.PostCount == nil && stats.OriginalNotesCount != nil && *stats.OriginalNotesCount >= 0 {
		v := *stats.OriginalNotesCount
		meta.PostCount = &v
	}
	if stats.Instances != nil && *stats.Instances >= 0 {
		v := *stats.Instances
		meta.PeerCount = &v
		return true
	}
	return false
}

func enrichFromMastodonV2Icon(ctx context.Context, base string, meta *models.InstanceMeta) {
	if meta.IconURL != "" {
		return
	}
	code, data, err := fetchProbeBody(ctx, http.MethodGet, base+"/api/v2/instance", "application/json", nil)
	if err != nil || code < 200 || code >= 300 || len(data) == 0 {
		return
	}
	var inst struct {
		Title string `json:"title"`
		Icon  []struct {
			Src  string `json:"src"`
			Size string `json:"size"`
		} `json:"icon"`
	}
	if err := json.Unmarshal(data, &inst); err != nil {
		return
	}
	if meta.NodeName == "" && inst.Title != "" {
		meta.NodeName = strings.TrimSpace(inst.Title)
	}
	// Prefer a crisp 48x48~192x192 icon if listed, otherwise first available icon.
	best := ""
	for _, ic := range inst.Icon {
		src := strings.TrimSpace(ic.Src)
		if src == "" {
			continue
		}
		if best == "" {
			best = src
		}
		if strings.HasPrefix(ic.Size, "48x") || strings.HasPrefix(ic.Size, "64x") || strings.HasPrefix(ic.Size, "72x") || strings.HasPrefix(ic.Size, "96x") {
			best = src
			break
		}
	}
	if best != "" {
		meta.IconURL = resolveAbsoluteHTTPURL(base+"/", best)
	}
}

func enrichFromMisskeyMetaIcon(ctx context.Context, base string, meta *models.InstanceMeta) {
	code, data, err := fetchProbeBody(ctx, http.MethodPost, base+"/api/meta", "application/json", []byte(`{"detail":false}`))
	if err != nil || code < 200 || code >= 300 || len(data) == 0 {
		return
	}
	var mk struct {
		Name    string `json:"name"`
		IconURL string `json:"iconUrl"`
	}
	if err := json.Unmarshal(data, &mk); err != nil {
		return
	}
	if meta.NodeName == "" && mk.Name != "" {
		meta.NodeName = strings.TrimSpace(mk.Name)
	}
	if meta.IconURL == "" && mk.IconURL != "" {
		meta.IconURL = resolveAbsoluteHTTPURL(base+"/", mk.IconURL)
	}
}

func resolveAbsoluteHTTPURL(baseRaw string, href string) string {
	href = strings.TrimSpace(html.UnescapeString(href))
	if href == "" || strings.HasPrefix(strings.ToLower(href), "data:") || strings.HasPrefix(strings.ToLower(href), "javascript:") {
		return ""
	}
	baseU, err1 := url.Parse(baseRaw)
	refU, err2 := url.Parse(href)
	if err1 != nil || err2 != nil {
		return ""
	}
	resolved := baseU.ResolveReference(refU)
	if resolved.Scheme != "http" && resolved.Scheme != "https" || resolved.Host == "" {
		return ""
	}
	return resolved.String()
}

// extractFaviconLinksFromHTML extracts prioritized favicon URLs from HTML <link> tags.
func extractFaviconLinksFromHTML(baseURL string, htmlBytes []byte) []string {
	text := string(htmlBytes)
	if idx := strings.Index(strings.ToLower(text), "</head>"); idx != -1 {
		text = text[:idx]
	}

	var primary []string
	var secondary []string
	seen := make(map[string]bool)

	for _, tag := range reLinkTag.FindAllString(text, 60) {
		attrs := make(map[string]string)
		for _, m := range reLinkAttr.FindAllStringSubmatch(tag, -1) {
			key := strings.ToLower(m[1])
			val := m[2]
			if val == "" {
				val = m[3]
			}
			if val == "" {
				val = m[4]
			}
			attrs[key] = val
		}

		relRaw := strings.ToLower(strings.TrimSpace(attrs["rel"]))
		hrefRaw := strings.TrimSpace(attrs["href"])
		if relRaw == "" || hrefRaw == "" {
			continue
		}

		tokens := strings.Fields(relRaw)
		isIcon := false
		isApple := false
		isMask := false
		for _, tok := range tokens {
			switch tok {
			case "icon":
				isIcon = true
			case "apple-touch-icon", "apple-touch-icon-precomposed":
				isApple = true
			case "mask-icon":
				isMask = true
			}
		}
		if isMask || (!isIcon && !isApple) {
			continue
		}

		resolved := resolveAbsoluteHTTPURL(baseURL, hrefRaw)
		if resolved == "" || seen[resolved] {
			continue
		}
		seen[resolved] = true
		if isIcon {
			primary = append(primary, resolved)
		} else {
			secondary = append(secondary, resolved)
		}
	}

	return append(primary, secondary...)
}

func detectSafeFaviconContentType(headerCT string, data []byte) string {
	if len(data) == 0 {
		return ""
	}
	trimmed := bytes.TrimSpace(data)
	// Reject HTML or JSON error responses masquerading as 200 OK.
	lowerPrefix := strings.ToLower(string(trimmed[:min(len(trimmed), 64)]))
	if strings.HasPrefix(lowerPrefix, "<!doctype html") || strings.HasPrefix(lowerPrefix, "<html") || strings.HasPrefix(lowerPrefix, "{") {
		return ""
	}

	// Detect ICO / CUR magic bytes.
	if len(data) >= 4 && data[0] == 0x00 && data[1] == 0x00 && (data[2] == 0x01 || data[2] == 0x02) && data[3] == 0x00 {
		return "image/x-icon"
	}

	// Detect SVG.
	ctLower := strings.ToLower(strings.TrimSpace(strings.Split(headerCT, ";")[0]))
	if ctLower == "image/svg+xml" || strings.Contains(lowerPrefix, "<svg") || (strings.HasPrefix(lowerPrefix, "<?xml") && bytes.Contains(bytes.ToLower(trimmed[:min(len(trimmed), 512)]), []byte("<svg"))) {
		return "image/svg+xml"
	}

	sniffed := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(data), ";")[0]))
	switch sniffed {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "image/x-icon", "image/vnd.microsoft.icon":
		return sniffed
	}
	if ctLower == "image/avif" || ctLower == "image/webp" || ctLower == "image/png" || ctLower == "image/x-icon" || ctLower == "image/vnd.microsoft.icon" {
		if strings.HasPrefix(sniffed, "image/") || sniffed == "application/octet-stream" {
			return ctLower
		}
	}
	return ""
}

func fetchAndCacheFavicon(ctx context.Context, domain string, base string, meta *models.InstanceMeta) {
	candidates := make([]string, 0, 6)
	seen := make(map[string]bool)
	addCandidate := func(u string) {
		u = strings.TrimSpace(u)
		if u == "" || seen[u] {
			return
		}
		seen[u] = true
		candidates = append(candidates, u)
	}

	// 1. Custom icon already discovered via API (Misskey /api/meta or Mastodon /api/v2/instance).
	addCandidate(meta.IconURL)

	// 2. Parse homepage HTML <link rel="icon"> / <link rel="apple-touch-icon"> for custom favicons.
	if code, _, htmlBody, err := fetchProbeBodyLimit(ctx, http.MethodGet, base+"/", "text/html,application/xhtml+xml", nil, maxHTMLHeadSize, 2); err == nil && code >= 200 && code < 300 && len(htmlBody) > 0 {
		for _, u := range extractFaviconLinksFromHTML(base+"/", htmlBody) {
			addCandidate(u)
		}
	}

	// 3. Standard /favicon.ico fallback.
	addCandidate(base + "/favicon.ico")

	tried := 0
	for _, candidate := range candidates {
		if tried >= 4 {
			break
		}
		tried++
		code, ct, data, err := fetchProbeBodyLimit(ctx, http.MethodGet, candidate, "image/*,*/*;q=0.8", nil, maxFaviconBodySize+1, 2)
		if err != nil || code < 200 || code >= 300 || len(data) == 0 || len(data) > maxFaviconBodySize {
			continue
		}
		safeCT := detectSafeFaviconContentType(ct, data)
		if safeCT == "" {
			continue
		}
		meta.IconURL = candidate
		if RelayState != nil && RelayState.RedisClient != nil {
			_ = models.SaveInstanceFavicon(RelayState.RedisClient, domain, safeCT, data)
		}
		return
	}
}

func fetchInstanceMetadata(ctx context.Context, domain string, wellKnownBody []byte) *models.InstanceMeta {
	meta := &models.InstanceMeta{}
	base := healthCheckScheme + "://" + domain

	if href := selectNodeinfoHref(wellKnownBody); href != "" {
		if u, err := url.Parse(href); err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != "" {
			if code, body, err := fetchProbeBody(ctx, http.MethodGet, href, "application/json", nil); err == nil && code >= 200 && code < 300 {
				parseNodeinfoIntoMeta(body, meta)
			}
		}
	}

	if isMisskeyFamily(meta.Software) {
		enrichFromMisskeyStatsAPI(ctx, base, meta)
		enrichFromMisskeyMetaIcon(ctx, base, meta)
	} else {
		ok := enrichFromMastodonInstanceAPI(ctx, base, meta)
		enrichFromMastodonV2Icon(ctx, base, meta)
		if !ok && meta.PeerCount == nil {
			enrichFromMisskeyStatsAPI(ctx, base, meta)
			enrichFromMisskeyMetaIcon(ctx, base, meta)
		}
	}

	fetchAndCacheFavicon(ctx, domain, base, meta)

	if meta.Software == "" && meta.SoftwareVersion == "" && meta.NodeName == "" && meta.IconURL == "" &&
		meta.UserCount == nil && meta.PostCount == nil && meta.PeerCount == nil {
		return nil
	}
	return meta
}

// probeInstance checks whether a federated instance is reachable and collects its NodeInfo/API metadata.
func probeInstance(ctx context.Context, domain string, actorID string) (bool, string, *models.InstanceMeta) {
	nodeinfoURL := healthCheckScheme + "://" + domain + "/.well-known/nodeinfo"
	code, wellKnownBody, err := fetchProbeBody(ctx, http.MethodGet, nodeinfoURL, "application/json", nil)
	if err == nil && code >= 200 && code < 400 {
		meta := fetchInstanceMetadata(ctx, domain, wellKnownBody)
		return true, "", meta
	}

	errMsg := ""
	if err != nil {
		errMsg = err.Error()
	} else {
		errMsg = fmt.Sprintf("HTTP %d %s", code, http.StatusText(code))
	}

	if actorID != "" {
		actorOK, actorErr := probeURL(ctx, actorID, "application/activity+json, application/ld+json")
		if actorOK {
			meta := fetchInstanceMetadata(ctx, domain, nil)
			return true, "", meta
		}
		if actorErr != "" {
			errMsg = actorErr
		}
	}

	return false, errMsg, nil
}

type probeTarget struct {
	Domain  string
	ActorID string
}

func collectJoinedTargets() []probeTarget {
	seen := make(map[string]probeTarget)
	for _, sub := range RelayState.SubscribersSnapshot() {
		seen[sub.Domain] = probeTarget{
			Domain:  sub.Domain,
			ActorID: sub.ActorID,
		}
	}
	for _, fol := range RelayState.FollowersSnapshot() {
		existing, exists := seen[fol.Domain]
		if !exists || existing.ActorID == "" {
			seen[fol.Domain] = probeTarget{
				Domain:  fol.Domain,
				ActorID: fol.ActorID,
			}
		}
	}
	targets := make([]probeTarget, 0, len(seen))
	for _, t := range seen {
		targets = append(targets, t)
	}
	return targets
}

// CheckSingleInstance probes one joined instance and stores the result in Redis.
func CheckSingleInstance(ctx context.Context, domain string) (models.InstanceHealth, error) {
	domain = models.NormalizeDomain(domain)
	if domain == "" {
		return models.InstanceHealth{}, errors.New("domain is required")
	}

	actorID := ""
	if sub := RelayState.SelectSubscriber(domain); sub != nil {
		actorID = sub.ActorID
	} else if fol := RelayState.SelectFollower(domain); fol != nil {
		actorID = fol.ActorID
	} else {
		return models.InstanceHealth{}, errors.New("domain is not subscribed to this relay")
	}

	probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	ok, errMsg, meta := probeInstance(probeCtx, domain, actorID)
	_ = models.RecordHealthCheckResult(RelayState.RedisClient, domain, ok, errMsg)
	if meta != nil {
		_ = models.SaveInstanceMeta(RelayState.RedisClient, domain, meta)
	}

	healthMap, err := models.LoadInstanceHealthMap(RelayState.RedisClient, []string{domain})
	if err != nil {
		return models.InstanceHealth{}, err
	}
	return healthMap[domain], nil
}

// CheckAllInstances concurrently probes all joined federated instances.
func CheckAllInstances(ctx context.Context) (HealthCheckSummary, error) {
	if !healthCheckRunning.CompareAndSwap(false, true) {
		return HealthCheckSummary{}, errors.New("health check is already running")
	}
	defer healthCheckRunning.Store(false)

	targets := collectJoinedTargets()
	summary := HealthCheckSummary{
		Total:     len(targets),
		CheckedAt: time.Now().Unix(),
	}
	if len(targets) == 0 {
		return summary, nil
	}

	const maxWorkers = 10
	workerCount := maxWorkers
	if len(targets) < workerCount {
		workerCount = len(targets)
	}

	jobs := make(chan probeTarget, len(targets))
	for _, t := range targets {
		jobs <- t
	}
	close(jobs)

	var onlineCount atomic.Int64
	var unreachableCount atomic.Int64
	var wg sync.WaitGroup

	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for target := range jobs {
				if ctx.Err() != nil {
					return
				}
				probeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
				ok, errMsg, meta := probeInstance(probeCtx, target.Domain, target.ActorID)
				cancel()

				_ = models.RecordHealthCheckResult(RelayState.RedisClient, target.Domain, ok, errMsg)
				if meta != nil {
					_ = models.SaveInstanceMeta(RelayState.RedisClient, target.Domain, meta)
				}
				if ok {
					onlineCount.Add(1)
				} else {
					unreachableCount.Add(1)
				}
			}
		}()
	}

	wg.Wait()
	summary.Online = int(onlineCount.Load())
	summary.Unreachable = int(unreachableCount.Load())
	summary.CheckedAt = time.Now().Unix()
	return summary, nil
}

// ParseHealthCheckInterval validates and normalizes a user-supplied interval string.
// Returns (duration, canonicalString, error). "0"/"off"/"disabled" disables periodic checks.
func ParseHealthCheckInterval(raw string) (time.Duration, string, error) {
	v := strings.TrimSpace(strings.ToLower(raw))
	if v == "" || v == "0" || v == "off" || v == "disabled" {
		return 0, "0", nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, "", errors.New("检测周期格式无效，请使用如 5m、10m、1h 或 0（关闭）")
	}
	if d < time.Minute {
		return 0, "", errors.New("定时检测周期不能小于 1 分钟（1m），如需关闭请设为 0")
	}
	if d > 24*time.Hour {
		return 0, "", errors.New("定时检测周期不能大于 24 小时（24h）")
	}
	return d, formatShortDuration(d), nil
}

func formatShortDuration(d time.Duration) string {
	if d <= 0 {
		return "0"
	}
	if d%time.Hour == 0 {
		return fmt.Sprintf("%dh", int(d/time.Hour))
	}
	if d%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return d.String()
}

func effectiveHealthCheckInterval() time.Duration {
	if RelayState != nil {
		if raw := RelayState.HealthCheckInterval(); raw != "" {
			if d, _, err := ParseHealthCheckInterval(raw); err == nil {
				return d
			}
		}
	}
	if GlobalConfig != nil {
		return GlobalConfig.HealthCheckInterval()
	}
	return 10 * time.Minute
}

func effectiveHealthCheckIntervalString() string {
	return formatShortDuration(effectiveHealthCheckInterval())
}

// NotifyHealthCheckIntervalChanged wakes the periodic health checker to apply an updated interval.
func NotifyHealthCheckIntervalChanged() {
	select {
	case healthReloadCh <- struct{}{}:
	default:
	}
}

// StartPeriodicHealthChecker runs an initial connectivity check shortly after startup
// and continues probing periodically using the live effective interval.
func StartPeriodicHealthChecker(ctx context.Context) {
	go func() {
		// Run an initial check shortly after startup when enabled so the list populates promptly.
		if interval := effectiveHealthCheckInterval(); interval > 0 {
			logrus.Infof("Periodic federation health check enabled (interval: %s)", formatShortDuration(interval))
			startupTimer := time.NewTimer(5 * time.Second)
			select {
			case <-ctx.Done():
				startupTimer.Stop()
				return
			case <-healthReloadCh:
				startupTimer.Stop()
			case <-startupTimer.C:
				if summary, err := CheckAllInstances(ctx); err == nil {
					logrus.Infof("Initial health check finished: total=%d online=%d unreachable=%d",
						summary.Total, summary.Online, summary.Unreachable)
				}
			}
		}

		for {
			interval := effectiveHealthCheckInterval()
			if interval <= 0 {
				select {
				case <-ctx.Done():
					return
				case <-healthReloadCh:
					continue
				}
			}

			timer := time.NewTimer(interval)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-healthReloadCh:
				timer.Stop()
				logrus.Infof("Periodic federation health check interval updated: %s", formatShortDuration(effectiveHealthCheckInterval()))
				continue
			case <-timer.C:
				summary, err := CheckAllInstances(ctx)
				if err != nil {
					logrus.Debug("Periodic health check skipped: ", err)
					continue
				}
				logrus.Infof("Periodic health check finished: total=%d online=%d unreachable=%d",
					summary.Total, summary.Online, summary.Unreachable)
			}
		}
	}()
}
