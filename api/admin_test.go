package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/spf13/viper"
	"github.com/yukimochi/Activity-Relay/models"
)

func setTestAdminConfig(t *testing.T, overrides map[string]interface{}) {
	t.Helper()
	keys := []string{
		"ADMIN_PASSWORD",
		"ADMIN_PATH",
		"ADMIN_ALLOWED_CIDRS",
		"ADMIN_TRUST_PROXY",
		"ADMIN_MAX_ATTEMPTS",
		"ADMIN_BAN_DURATION",
		"MANUALLY_ACCEPT",
	}
	orig := make(map[string]interface{}, len(keys))
	for _, k := range keys {
		orig[k] = viper.Get(k)
		viper.Set(k, nil)
	}
	for k, v := range overrides {
		viper.Set(k, v)
	}

	cfg, err := models.NewRelayConfig()
	if err != nil {
		t.Fatalf("failed to reload test config: %v", err)
	}
	prevCfg := GlobalConfig
	prevDelay := adminFailDelay
	GlobalConfig = cfg
	adminFailDelay = 0
	t.Cleanup(func() {
		for k, v := range orig {
			viper.Set(k, v)
		}
		GlobalConfig = prevCfg
		adminFailDelay = prevDelay
	})
}

func TestPublicStatusAndHiddenFrontendEntry(t *testing.T) {
	RelayState.RedisClient.FlushAll(context.TODO()).Result()
	RelayState.Load()

	RelayState.AddSubscriber(models.Subscriber{
		Domain:   "healthy.example.com",
		InboxURL: "https://healthy.example.com/inbox",
		ActorID:  "https://healthy.example.com/actor",
	})
	_ = models.RecordDeliverySuccess(RelayState.RedisClient, "healthy.example.com")

	RelayState.AddSubscriber(models.Subscriber{
		Domain:   "dead.example.com",
		InboxURL: "https://dead.example.com/inbox",
		ActorID:  "https://dead.example.com/actor",
	})
	_ = models.RecordHealthCheckResult(RelayState.RedisClient, "dead.example.com", false, "dial tcp: no such host")

	RelayState.SetBlockedDomainWithMeta("evil.example.com", "恶意垃圾站")

	req := httptest.NewRequest(http.MethodGet, "/api/public/status", nil)
	rec := httptest.NewRecorder()
	handlePublicStatus(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	var resp PublicStatusResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("failed to decode public status: %v", err)
	}
	if resp.Stats.TotalJoined != 2 || resp.Stats.Joined != 1 || resp.Stats.Unreachable != 1 || resp.Stats.Blocked != 1 {
		t.Fatalf("unexpected stats: %+v", resp.Stats)
	}
	wantHandle := "@relay@" + GlobalConfig.ServerHostname().Host
	if resp.Relay.Handle != wantHandle {
		t.Fatalf("expected relay handle %q, got %q", wantHandle, resp.Relay.Handle)
	}
	if len(resp.Joined) != 1 || resp.Joined[0].Domain != "healthy.example.com" {
		t.Fatalf("unexpected joined list: %+v", resp.Joined)
	}
	if len(resp.Unreachable) != 1 || resp.Unreachable[0].Domain != "dead.example.com" {
		t.Fatalf("unexpected unreachable list: %+v", resp.Unreachable)
	}
	if len(resp.Blocked) != 1 || resp.Blocked[0].Domain != "evil.example.com" || resp.Blocked[0].Reason != "恶意垃圾站" {
		t.Fatalf("unexpected blocked list: %+v", resp.Blocked)
	}

	// Verify public HTML page contains federation lists and NO admin entry link
	pageRec := httptest.NewRecorder()
	handleRootRouter(pageRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if pageRec.Code != http.StatusOK || !bytes.Contains(pageRec.Body.Bytes(), []byte("已加入")) || !bytes.Contains(pageRec.Body.Bytes(), []byte("已失联")) || !bytes.Contains(pageRec.Body.Bytes(), []byte("已禁止")) {
		t.Fatalf("unexpected public page response: code=%d", pageRec.Code)
	}
	if bytes.Contains(pageRec.Body.Bytes(), []byte("/admin")) || bytes.Contains(pageRec.Body.Bytes(), []byte("管理面板")) {
		t.Fatal("public page must not expose /admin link or admin entry text")
	}

	// Verify /assets/ blocks admin.js and admin.html while serving style.css and app.js
	assetsHandler := handleWebAssets()
	for _, hidden := range []string{"/assets/admin.js", "/assets/admin.html", "/assets/index.html"} {
		r := httptest.NewRecorder()
		assetsHandler.ServeHTTP(r, httptest.NewRequest(http.MethodGet, hidden, nil))
		if r.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for %s, got %d", hidden, r.Code)
		}
	}
	for _, pub := range []string{"/assets/style.css", "/assets/app.js"} {
		r := httptest.NewRecorder()
		assetsHandler.ServeHTTP(r, httptest.NewRequest(http.MethodGet, pub, nil))
		if r.Code != http.StatusOK {
			t.Fatalf("expected 200 for %s, got %d", pub, r.Code)
		}
	}
}

func TestHiddenAdminPathAndIPAllowlist(t *testing.T) {
	RelayState.RedisClient.FlushAll(context.TODO()).Result()
	RelayState.Load()

	// 1. Disabled when ADMIN_PASSWORD is empty -> /admin and derived paths return 404
	setTestAdminConfig(t, map[string]interface{}{"ADMIN_PASSWORD": ""})
	rec := httptest.NewRecorder()
	handleRootRouter(rec, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when admin disabled, got %d", rec.Code)
	}

	// 2. Auto-derived stealth path when ADMIN_PATH is omitted -> /admin returns 404
	setTestAdminConfig(t, map[string]interface{}{
		"ADMIN_PASSWORD": "s3cr3t-pass",
	})
	autoPath := GlobalConfig.AdminPath()
	if !strings.HasPrefix(autoPath, "/manage-") || len(autoPath) != len("/manage-")+16 {
		t.Fatalf("expected deterministic hidden /manage-<16hex> path, got %q", autoPath)
	}

	decoyRec := httptest.NewRecorder()
	handleRootRouter(decoyRec, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if decoyRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on decoy /admin, got %d", decoyRec.Code)
	}

	decoyAPIRec := httptest.NewRecorder()
	handleRootRouter(decoyAPIRec, httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"password":"s3cr3t-pass"}`)))
	if decoyAPIRec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 on decoy /api/admin/login, got %d", decoyAPIRec.Code)
	}

	// 3. Custom ADMIN_PATH + IP allowlist
	setTestAdminConfig(t, map[string]interface{}{
		"ADMIN_PASSWORD":      "s3cr3t-pass",
		"ADMIN_PATH":          "/ops-hidden-9x",
		"ADMIN_ALLOWED_CIDRS": "10.0.0.0/8,192.0.2.5",
	})

	blockedIPReq := httptest.NewRequest(http.MethodGet, "/ops-hidden-9x", nil)
	blockedIPReq.RemoteAddr = "198.51.100.22:54321"
	blockedIPRec := httptest.NewRecorder()
	handleRootRouter(blockedIPRec, blockedIPReq)
	if blockedIPRec.Code != http.StatusNotFound {
		t.Fatalf("expected stealth 404 for non-whitelisted IP, got %d", blockedIPRec.Code)
	}

	allowedIPReq := httptest.NewRequest(http.MethodGet, "/ops-hidden-9x", nil)
	allowedIPReq.RemoteAddr = "192.0.2.5:12345"
	allowedIPRec := httptest.NewRecorder()
	handleRootRouter(allowedIPRec, allowedIPReq)
	if allowedIPRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for whitelisted IP, got %d", allowedIPRec.Code)
	}
	if allowedIPRec.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatalf("expected Referrer-Policy: no-referrer, got %q", allowedIPRec.Header().Get("Referrer-Policy"))
	}
	if !strings.Contains(allowedIPRec.Header().Get("X-Robots-Tag"), "noindex") {
		t.Fatalf("expected X-Robots-Tag noindex, got %q", allowedIPRec.Header().Get("X-Robots-Tag"))
	}

	scriptReq := httptest.NewRequest(http.MethodGet, "/ops-hidden-9x/admin.js", nil)
	scriptReq.RemoteAddr = "10.1.2.3:9999"
	scriptRec := httptest.NewRecorder()
	handleRootRouter(scriptRec, scriptReq)
	if scriptRec.Code != http.StatusOK {
		t.Fatalf("expected 200 for hidden admin.js, got %d", scriptRec.Code)
	}
}

func TestAdminBruteForceBlockingAndAntiSpoofing(t *testing.T) {
	RelayState.RedisClient.FlushAll(context.TODO()).Result()
	RelayState.Load()

	setTestAdminConfig(t, map[string]interface{}{
		"ADMIN_PASSWORD":     "correct-horse-battery",
		"ADMIN_PATH":         "/hidden-vault",
		"ADMIN_MAX_ATTEMPTS": 3,
		"ADMIN_BAN_DURATION": "10m",
		"ADMIN_TRUST_PROXY":  false,
	})

	// Send 3 wrong login attempts with spoofed X-Forwarded-For headers; all must count against RemoteAddr!
	for i := 1; i <= 3; i++ {
		req := httptest.NewRequest(http.MethodPost, "/hidden-vault/api/login", bytes.NewBufferString(`{"password":"wrong"}`))
		req.RemoteAddr = "203.0.113.10:40000"
		req.Header.Set("X-Forwarded-For", "1.1.1."+string(rune('0'+i)))
		rec := httptest.NewRecorder()
		handleRootRouter(rec, req)
		if i < 3 && rec.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: expected 401, got %d", i, rec.Code)
		}
		if i == 3 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("attempt 3: expected 429 ban, got %d: %s", rec.Code, rec.Body.String())
		}
	}

	// Even the CORRECT password from the banned IP must now be rejected with 429!
	goodReq := httptest.NewRequest(http.MethodPost, "/hidden-vault/api/login", bytes.NewBufferString(`{"password":"correct-horse-battery"}`))
	goodReq.RemoteAddr = "203.0.113.10:40001"
	goodRec := httptest.NewRecorder()
	handleRootRouter(goodRec, goodReq)
	if goodRec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected banned IP to receive 429 even with correct password, got %d", goodRec.Code)
	}
	if goodRec.Header().Get("Retry-After") == "" {
		t.Fatal("expected Retry-After header on 429 response")
	}

	// Invalid Bearer token brute-force from another IP must also trigger 429!
	for i := 1; i <= 3; i++ {
		req := httptest.NewRequest(http.MethodGet, "/hidden-vault/api/dashboard", nil)
		req.RemoteAddr = "203.0.113.99:50000"
		req.Header.Set("Authorization", "Bearer wrong-token")
		rec := httptest.NewRecorder()
		handleRootRouter(rec, req)
		if i < 3 && rec.Code != http.StatusUnauthorized {
			t.Fatalf("bearer attempt %d: expected 401, got %d", i, rec.Code)
		}
		if i == 3 && rec.Code != http.StatusTooManyRequests {
			t.Fatalf("bearer attempt 3: expected 429 ban, got %d", rec.Code)
		}
	}
}

func TestAdminAuthAndManagementFlow(t *testing.T) {
	RelayState.RedisClient.FlushAll(context.TODO()).Result()
	RelayState.Load()

	setTestAdminConfig(t, map[string]interface{}{
		"ADMIN_PASSWORD": "s3cr3t-pass",
		"ADMIN_PATH":     "/secret-ops",
	})

	// 1. Unauthenticated dashboard request -> 401
	unauthReq := httptest.NewRequest(http.MethodGet, "/secret-ops/api/dashboard", nil)
	unauthReq.RemoteAddr = "127.0.0.1:12345"
	unauthRec := httptest.NewRecorder()
	handleRootRouter(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when unauthenticated, got %d", unauthRec.Code)
	}

	// 2. Login via hidden path & verify cookie is scoped to ADMIN_PATH
	loginReq := httptest.NewRequest(http.MethodPost, "/secret-ops/api/login", bytes.NewBufferString(`{"password":"s3cr3t-pass"}`))
	loginReq.RemoteAddr = "127.0.0.1:12345"
	loginRec := httptest.NewRecorder()
	handleRootRouter(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie after login")
	}
	sessionCookie := cookies[0]
	if sessionCookie.Path != "/secret-ops" {
		t.Fatalf("expected cookie path '/secret-ops', got %q", sessionCookie.Path)
	}

	// 3. Seed joined, unreachable, and bad instances
	RelayState.AddSubscriber(models.Subscriber{
		Domain:   "good.example.com",
		InboxURL: "https://good.example.com/inbox",
	})
	RelayState.AddSubscriber(models.Subscriber{
		Domain:   "dead1.example.com",
		InboxURL: "https://dead1.example.com/inbox",
	})
	RelayState.AddSubscriber(models.Subscriber{
		Domain:   "dead2.example.com",
		InboxURL: "https://dead2.example.com/inbox",
	})
	RelayState.AddSubscriber(models.Subscriber{
		Domain:   "bad.example.com",
		InboxURL: "https://bad.example.com/inbox",
	})
	_ = models.RecordHealthCheckResult(RelayState.RedisClient, "dead1.example.com", false, "timeout")
	_ = models.RecordHealthCheckResult(RelayState.RedisClient, "dead2.example.com", false, "HTTP 503")

	// 4. Block bad.example.com -> should block AND remove from subscribers
	blockReq := httptest.NewRequest(http.MethodPost, "/secret-ops/api/domains/block", bytes.NewBufferString(`{"domain":"bad.example.com","reason":"违规内容","sendReject":false}`))
	blockReq.RemoteAddr = "127.0.0.1:12345"
	blockReq.AddCookie(sessionCookie)
	blockRec := httptest.NewRecorder()
	handleRootRouter(blockRec, blockReq)
	if blockRec.Code != http.StatusOK {
		t.Fatalf("expected 200 blocking domain, got %d: %s", blockRec.Code, blockRec.Body.String())
	}
	if RelayState.SelectSubscriber("bad.example.com") != nil {
		t.Fatal("expected blocked domain to be removed from subscribers")
	}
	if !contains(RelayState.BlockedDomainsSnapshot(), "bad.example.com") {
		t.Fatal("expected bad.example.com to be in blocked domains")
	}

	// 5. Prune unreachable domains -> should remove dead1 & dead2, keep good
	pruneReq := httptest.NewRequest(http.MethodPost, "/secret-ops/api/domains/prune-unreachable", bytes.NewBufferString(`{"sendReject":false}`))
	pruneReq.RemoteAddr = "127.0.0.1:12345"
	pruneReq.AddCookie(sessionCookie)
	pruneRec := httptest.NewRecorder()
	handleRootRouter(pruneRec, pruneReq)
	if pruneRec.Code != http.StatusOK {
		t.Fatalf("expected 200 pruning unreachable, got %d: %s", pruneRec.Code, pruneRec.Body.String())
	}
	if RelayState.SelectSubscriber("dead1.example.com") != nil || RelayState.SelectSubscriber("dead2.example.com") != nil {
		t.Fatal("expected dead1 and dead2 to be pruned")
	}
	if RelayState.SelectSubscriber("good.example.com") == nil {
		t.Fatal("expected good.example.com to remain subscribed")
	}

	// 6. Unblock bad.example.com using Bearer token
	unblockReq := httptest.NewRequest(http.MethodPost, "/secret-ops/api/domains/unblock", bytes.NewBufferString(`{"domain":"bad.example.com"}`))
	unblockReq.RemoteAddr = "127.0.0.1:12345"
	unblockReq.Header.Set("Authorization", "Bearer s3cr3t-pass")
	unblockRec := httptest.NewRecorder()
	handleRootRouter(unblockRec, unblockReq)
	if unblockRec.Code != http.StatusOK {
		t.Fatalf("expected 200 unblocking domain, got %d", unblockRec.Code)
	}
	if contains(RelayState.BlockedDomainsSnapshot(), "bad.example.com") {
		t.Fatal("expected bad.example.com to be unblocked")
	}

	// 7. Default join policy is auto-accept (manuallyAccept=false) and can be toggled via API
	if RelayState.IsManuallyAccept() {
		t.Fatal("expected default join policy to be auto-accept (manuallyAccept=false)")
	}
	cfgReq := httptest.NewRequest(http.MethodPost, "/secret-ops/api/config", bytes.NewBufferString(`{"manuallyAccept":true}`))
	cfgReq.RemoteAddr = "127.0.0.1:12345"
	cfgReq.AddCookie(sessionCookie)
	cfgRec := httptest.NewRecorder()
	handleRootRouter(cfgRec, cfgReq)
	if cfgRec.Code != http.StatusOK || !RelayState.IsManuallyAccept() {
		t.Fatalf("expected manuallyAccept=true after config update, code=%d val=%v", cfgRec.Code, RelayState.IsManuallyAccept())
	}

	cfgOffReq := httptest.NewRequest(http.MethodPost, "/secret-ops/api/config", bytes.NewBufferString(`{"manuallyAccept":false,"healthCheckInterval":"5m"}`))
	cfgOffReq.RemoteAddr = "127.0.0.1:12345"
	cfgOffReq.AddCookie(sessionCookie)
	cfgOffRec := httptest.NewRecorder()
	handleRootRouter(cfgOffRec, cfgOffReq)
	if cfgOffRec.Code != http.StatusOK || RelayState.IsManuallyAccept() || effectiveHealthCheckIntervalString() != "5m" {
		t.Fatalf("expected manuallyAccept=false and interval=5m, code=%d val=%v interval=%s", cfgOffRec.Code, RelayState.IsManuallyAccept(), effectiveHealthCheckIntervalString())
	}

	badIntervalReq := httptest.NewRequest(http.MethodPost, "/secret-ops/api/config", bytes.NewBufferString(`{"healthCheckInterval":"10s"}`))
	badIntervalReq.RemoteAddr = "127.0.0.1:12345"
	badIntervalReq.AddCookie(sessionCookie)
	badIntervalRec := httptest.NewRecorder()
	handleRootRouter(badIntervalRec, badIntervalReq)
	if badIntervalRec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for sub-1m interval, got %d", badIntervalRec.Code)
	}
}

func TestProbeInstanceMetadataMastodonAndMisskey(t *testing.T) {
	origClient := healthCheckClient
	origScheme := healthCheckScheme
	t.Cleanup(func() {
		healthCheckClient = origClient
		healthCheckScheme = origScheme
	})
	healthCheckScheme = "http"

	t.Run("Mastodon NodeInfo + /api/v1/instance", func(t *testing.T) {
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/.well-known/nodeinfo":
				_, _ = w.Write([]byte(`{"links":[{"rel":"http://nodeinfo.diaspora.software/ns/schema/2.1","href":"` + srv.URL + `/nodeinfo/2.1"}]}`))
			case "/nodeinfo/2.1":
				_, _ = w.Write([]byte(`{"software":{"name":"mastodon","version":"4.3.2"},"usage":{"users":{"total":321},"localPosts":9876},"metadata":{"nodeName":"Masto Demo"}}`))
			case "/api/v1/instance":
				_, _ = w.Write([]byte(`{"title":"Masto Demo","version":"4.3.2","stats":{"user_count":321,"status_count":9876,"domain_count":1540}}`))
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		healthCheckClient = srv.Client()

		u, _ := url.Parse(srv.URL)
		ok, errMsg, meta := probeInstance(context.Background(), u.Host, "")
		if !ok || errMsg != "" || meta == nil {
			t.Fatalf("expected reachable mastodon meta, ok=%v err=%q meta=%+v", ok, errMsg, meta)
		}
		if meta.Software != "mastodon" || meta.SoftwareVersion != "4.3.2" || meta.NodeName != "Masto Demo" {
			t.Fatalf("unexpected software meta: %+v", meta)
		}
		if meta.UserCount == nil || *meta.UserCount != 321 || meta.PostCount == nil || *meta.PostCount != 9876 || meta.PeerCount == nil || *meta.PeerCount != 1540 {
			t.Fatalf("unexpected mastodon counts: %+v", meta)
		}
	})

	t.Run("Misskey NodeInfo + POST /api/stats + POST /api/meta custom iconUrl", func(t *testing.T) {
		// Minimal valid 1x1 PNG bytes
		pngBytes := []byte{
			0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A,
			0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
			0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01,
			0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
			0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41,
			0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
			0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00,
			0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
			0x42, 0x60, 0x82,
		}
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/.well-known/nodeinfo":
				_, _ = w.Write([]byte(`{"links":[{"rel":"http://nodeinfo.diaspora.software/ns/schema/2.1","href":"` + srv.URL + `/nodeinfo/2.1"}]}`))
			case r.URL.Path == "/nodeinfo/2.1":
				_, _ = w.Write([]byte(`{"software":{"name":"misskey","version":"2025.3.0"},"usage":{"users":{"total":88},"localPosts":4500},"metadata":{"nodeName":"Misskey Hub"}}`))
			case r.URL.Path == "/api/stats" && r.Method == http.MethodPost:
				_, _ = w.Write([]byte(`{"instances":890,"originalUsersCount":88,"originalNotesCount":4500}`))
			case r.URL.Path == "/api/meta" && r.Method == http.MethodPost:
				_, _ = w.Write([]byte(`{"name":"Misskey Hub","iconUrl":"/custom/brand-icon.png"}`))
			case r.URL.Path == "/custom/brand-icon.png":
				w.Header().Set("Content-Type", "image/png")
				_, _ = w.Write(pngBytes)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		healthCheckClient = srv.Client()

		u, _ := url.Parse(srv.URL)
		RelayState.AddSubscriber(models.Subscriber{Domain: u.Host, InboxURL: srv.URL + "/inbox"})
		t.Cleanup(func() { RelayState.DelSubscriber(u.Host) })

		ok, errMsg, meta := probeInstance(context.Background(), u.Host, "")
		if !ok || errMsg != "" || meta == nil {
			t.Fatalf("expected reachable misskey meta, ok=%v err=%q meta=%+v", ok, errMsg, meta)
		}
		if meta.Software != "misskey" || meta.SoftwareVersion != "2025.3.0" || meta.PeerCount == nil || *meta.PeerCount != 890 {
			t.Fatalf("unexpected misskey meta: %+v", meta)
		}
		if meta.IconURL != srv.URL+"/custom/brand-icon.png" {
			t.Fatalf("expected custom iconUrl %q, got %q", srv.URL+"/custom/brand-icon.png", meta.IconURL)
		}

		// Verify cached favicon is served safely via /api/public/favicon
		favRec := httptest.NewRecorder()
		handlePublicFavicon(favRec, httptest.NewRequest(http.MethodGet, "/api/public/favicon?domain="+url.QueryEscape(u.Host), nil))
		if favRec.Code != http.StatusOK || favRec.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("expected 200 image/png from /api/public/favicon, got %d %q", favRec.Code, favRec.Header().Get("Content-Type"))
		}
		if !strings.Contains(favRec.Header().Get("Content-Security-Policy"), "sandbox") {
			t.Fatalf("expected CSP sandbox header on favicon response, got %q", favRec.Header().Get("Content-Security-Policy"))
		}

		// Verify non-subscribed domain is rejected with 404 (no open proxy)
		unsubRec := httptest.NewRecorder()
		handlePublicFavicon(unsubRec, httptest.NewRequest(http.MethodGet, "/api/public/favicon?domain=unsubscribed.example", nil))
		if unsubRec.Code != http.StatusNotFound {
			t.Fatalf("expected 404 for unsubscribed domain favicon, got %d", unsubRec.Code)
		}
	})

	t.Run("Custom HTML <link rel=icon> favicon discovery", func(t *testing.T) {
		svgIcon := []byte(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16"><circle cx="8" cy="8" r="7" fill="#007aff"/></svg>`)
		var srv *httptest.Server
		srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/.well-known/nodeinfo":
				_, _ = w.Write([]byte(`{"links":[]}`))
			case "/":
				w.Header().Set("Content-Type", "text/html")
				_, _ = w.Write([]byte(`<!doctype html><html><head><link rel="shortcut icon" href="/assets/custom-logo.svg"></head><body>hi</body></html>`))
			case "/assets/custom-logo.svg":
				w.Header().Set("Content-Type", "image/svg+xml")
				_, _ = w.Write(svgIcon)
			default:
				http.NotFound(w, r)
			}
		}))
		defer srv.Close()
		healthCheckClient = srv.Client()

		u, _ := url.Parse(srv.URL)
		ok, _, meta := probeInstance(context.Background(), u.Host, "")
		if !ok || meta == nil || meta.IconURL != srv.URL+"/assets/custom-logo.svg" {
			t.Fatalf("expected custom HTML link favicon, got ok=%v meta=%+v", ok, meta)
		}
		ct, data, found := models.LoadInstanceFavicon(RelayState.RedisClient, u.Host)
		if !found || ct != "image/svg+xml" || len(data) == 0 {
			t.Fatalf("expected cached svg favicon, found=%v ct=%q len=%d", found, ct, len(data))
		}
	})
}
