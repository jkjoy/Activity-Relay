package models

import (
	"context"
	"testing"
)

func TestNormalizeDomain(t *testing.T) {
	cases := map[string]string{
		"  Example.COM  ":            "example.com",
		"https://bad.site/about":     "bad.site",
		"http://Sub.Example.Org/foo": "sub.example.org",
		"social.example.net":         "social.example.net",
	}
	for input, want := range cases {
		if got := NormalizeDomain(input); got != want {
			t.Errorf("NormalizeDomain(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestInstanceHealthTracking(t *testing.T) {
	relayState.RedisClient.FlushAll(context.TODO()).Result()

	domain := "dead.example.org"
	if err := RecordDeliveryFailure(relayState.RedisClient, domain, "connection refused", 3); err != nil {
		t.Fatal(err)
	}
	if err := RecordDeliveryFailure(relayState.RedisClient, domain, "connection refused", 3); err != nil {
		t.Fatal(err)
	}
	hm, err := LoadInstanceHealthMap(relayState.RedisClient, []string{domain})
	if err != nil {
		t.Fatal(err)
	}
	if hm[domain].Status == HealthStatusUnreachable {
		t.Fatalf("expected domain not to be unreachable before threshold, got %+v", hm[domain])
	}
	if hm[domain].FailCount != 2 {
		t.Fatalf("expected failCount=2, got %d", hm[domain].FailCount)
	}

	if err := RecordDeliveryFailure(relayState.RedisClient, domain, "timeout", 3); err != nil {
		t.Fatal(err)
	}
	hm, err = LoadInstanceHealthMap(relayState.RedisClient, []string{domain})
	if err != nil {
		t.Fatal(err)
	}
	if hm[domain].Status != HealthStatusUnreachable || hm[domain].FailCount != 3 || hm[domain].LastError != "timeout" {
		t.Fatalf("expected unreachable health after 3 failures, got %+v", hm[domain])
	}

	if err := RecordDeliverySuccess(relayState.RedisClient, domain); err != nil {
		t.Fatal(err)
	}
	hm, err = LoadInstanceHealthMap(relayState.RedisClient, []string{domain})
	if err != nil {
		t.Fatal(err)
	}
	if hm[domain].Status != HealthStatusOnline || hm[domain].FailCount != 0 || hm[domain].LastError != "" {
		t.Fatalf("expected online reset after delivery success, got %+v", hm[domain])
	}

	if err := RecordHealthCheckResult(relayState.RedisClient, domain, false, "HTTP 502 Bad Gateway"); err != nil {
		t.Fatal(err)
	}
	hm, err = LoadInstanceHealthMap(relayState.RedisClient, []string{domain})
	if err != nil {
		t.Fatal(err)
	}
	if hm[domain].Status != HealthStatusUnreachable || hm[domain].LastError != "HTTP 502 Bad Gateway" {
		t.Fatalf("expected immediate unreachable status after failed active probe, got %+v", hm[domain])
	}

	users := int64(42)
	posts := int64(0)
	peers := int64(128)
	if err := SaveInstanceMeta(relayState.RedisClient, domain, &InstanceMeta{
		Software:        "mastodon",
		SoftwareVersion: "4.3.2",
		NodeName:        "Test Mastodon",
		UserCount:       &users,
		PostCount:       &posts,
		PeerCount:       &peers,
	}); err != nil {
		t.Fatal(err)
	}
	// Delivery success should preserve cached instance metadata
	if err := RecordDeliverySuccess(relayState.RedisClient, domain); err != nil {
		t.Fatal(err)
	}
	hm, err = LoadInstanceHealthMap(relayState.RedisClient, []string{domain})
	if err != nil {
		t.Fatal(err)
	}
	h := hm[domain]
	if h.Software != "mastodon" || h.SoftwareVersion != "4.3.2" || h.NodeName != "Test Mastodon" {
		t.Fatalf("unexpected software metadata: %+v", h)
	}
	if h.UserCount == nil || *h.UserCount != 42 || h.PostCount == nil || *h.PostCount != 0 || h.PeerCount == nil || *h.PeerCount != 128 {
		t.Fatalf("unexpected count metadata: %+v", h)
	}

	// Verify AddSubscriber records joined_at and LoadInstanceHealthMap reads it
	relayState.AddSubscriber(Subscriber{
		Domain:   "joined.example.org",
		InboxURL: "https://joined.example.org/inbox",
	})
	<-ch
	hm, err = LoadInstanceHealthMap(relayState.RedisClient, []string{"joined.example.org"})
	if err != nil {
		t.Fatal(err)
	}
	if hm["joined.example.org"].JoinedAt == 0 {
		t.Fatalf("expected non-zero JoinedAt for newly added subscriber, got %+v", hm["joined.example.org"])
	}
}

func TestBlockedDomainWithMeta(t *testing.T) {
	relayState.RedisClient.FlushAll(context.TODO()).Result()

	relayState.SetBlockedDomainWithMeta("https://Spam.Example.COM/users/bot", "垃圾广告站")
	<-ch

	list, err := relayState.LoadBlockedDomainsWithMeta()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 {
		t.Fatalf("expected 1 blocked domain, got %d", len(list))
	}
	if list[0].Domain != "spam.example.com" || list[0].Reason != "垃圾广告站" || list[0].BlockedAt == 0 {
		t.Fatalf("unexpected blocked meta: %+v", list[0])
	}

	relayState.SetBlockedDomain("spam.example.com", false)
	<-ch

	list, err = relayState.LoadBlockedDomainsWithMeta()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 0 {
		t.Fatalf("expected 0 blocked domains after unblock, got %d", len(list))
	}
}
