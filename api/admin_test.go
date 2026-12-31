package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spf13/viper"
	"github.com/yukimochi/Activity-Relay/models"
)

func setTestAdminPassword(t *testing.T, password string) {
	t.Helper()
	orig := viper.GetString("ADMIN_PASSWORD")
	viper.Set("ADMIN_PASSWORD", password)
	cfg, err := models.NewRelayConfig()
	if err != nil {
		t.Fatalf("failed to reload test config: %v", err)
	}
	prevCfg := GlobalConfig
	GlobalConfig = cfg
	t.Cleanup(func() {
		viper.Set("ADMIN_PASSWORD", orig)
		GlobalConfig = prevCfg
	})
}

func TestPublicStatusAndFrontendPages(t *testing.T) {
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
	if len(resp.Joined) != 1 || resp.Joined[0].Domain != "healthy.example.com" {
		t.Fatalf("unexpected joined list: %+v", resp.Joined)
	}
	if len(resp.Unreachable) != 1 || resp.Unreachable[0].Domain != "dead.example.com" {
		t.Fatalf("unexpected unreachable list: %+v", resp.Unreachable)
	}
	if len(resp.Blocked) != 1 || resp.Blocked[0].Domain != "evil.example.com" || resp.Blocked[0].Reason != "恶意垃圾站" {
		t.Fatalf("unexpected blocked list: %+v", resp.Blocked)
	}

	// Verify embedded HTML pages
	pageRec := httptest.NewRecorder()
	handlePublicPage(pageRec, httptest.NewRequest(http.MethodGet, "/", nil))
	if pageRec.Code != http.StatusOK || !bytes.Contains(pageRec.Body.Bytes(), []byte("已加入中继")) {
		t.Fatalf("unexpected public page response: code=%d", pageRec.Code)
	}

	adminRec := httptest.NewRecorder()
	handleAdminPage(adminRec, httptest.NewRequest(http.MethodGet, "/admin", nil))
	if adminRec.Code != http.StatusOK || !bytes.Contains(adminRec.Body.Bytes(), []byte("中继管理面板")) {
		t.Fatalf("unexpected admin page response: code=%d", adminRec.Code)
	}
}

func TestAdminAuthAndManagementFlow(t *testing.T) {
	RelayState.RedisClient.FlushAll(context.TODO()).Result()
	RelayState.Load()

	// 1. Disabled when ADMIN_PASSWORD is empty
	setTestAdminPassword(t, "")
	rec := httptest.NewRecorder()
	requireAdminAuth(handleAdminDashboard)(rec, httptest.NewRequest(http.MethodGet, "/api/admin/dashboard", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when admin password unset, got %d", rec.Code)
	}

	// 2. Enable admin password & login via cookie
	setTestAdminPassword(t, "s3cr3t-pass")

	unauthRec := httptest.NewRecorder()
	requireAdminAuth(handleAdminDashboard)(unauthRec, httptest.NewRequest(http.MethodGet, "/api/admin/dashboard", nil))
	if unauthRec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when unauthenticated, got %d", unauthRec.Code)
	}

	loginReq := httptest.NewRequest(http.MethodPost, "/api/admin/login", bytes.NewBufferString(`{"password":"s3cr3t-pass"}`))
	loginRec := httptest.NewRecorder()
	handleAdminLogin(loginRec, loginReq)
	if loginRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on login, got %d: %s", loginRec.Code, loginRec.Body.String())
	}
	cookies := loginRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("expected session cookie after login")
	}
	sessionCookie := cookies[0]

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
	blockReq := httptest.NewRequest(http.MethodPost, "/api/admin/domains/block", bytes.NewBufferString(`{"domain":"bad.example.com","reason":"违规内容","sendReject":false}`))
	blockReq.AddCookie(sessionCookie)
	blockRec := httptest.NewRecorder()
	requireAdminAuth(handleAdminDomainBlock)(blockRec, blockReq)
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
	pruneReq := httptest.NewRequest(http.MethodPost, "/api/admin/domains/prune-unreachable", bytes.NewBufferString(`{"sendReject":false}`))
	pruneReq.AddCookie(sessionCookie)
	pruneRec := httptest.NewRecorder()
	requireAdminAuth(handleAdminPruneUnreachable)(pruneRec, pruneReq)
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
	unblockReq := httptest.NewRequest(http.MethodPost, "/api/admin/domains/unblock", bytes.NewBufferString(`{"domain":"bad.example.com"}`))
	unblockReq.Header.Set("Authorization", "Bearer s3cr3t-pass")
	unblockRec := httptest.NewRecorder()
	requireAdminAuth(handleAdminDomainUnblock)(unblockRec, unblockReq)
	if unblockRec.Code != http.StatusOK {
		t.Fatalf("expected 200 unblocking domain, got %d", unblockRec.Code)
	}
	if contains(RelayState.BlockedDomainsSnapshot(), "bad.example.com") {
		t.Fatal("expected bad.example.com to be unblocked")
	}
}
