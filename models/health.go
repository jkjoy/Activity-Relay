package models

import (
	"context"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

const (
	HealthStatusUnknown     = "unknown"
	HealthStatusOnline      = "online"
	HealthStatusUnreachable = "unreachable"
)

// InstanceMeta stores discovered metadata for a federated instance.
type InstanceMeta struct {
	Software        string `json:"software,omitempty"`
	SoftwareVersion string `json:"softwareVersion,omitempty"`
	NodeName        string `json:"nodeName,omitempty"`
	IconURL         string `json:"iconUrl,omitempty"`
	UserCount       *int64 `json:"userCount,omitempty"`
	PostCount       *int64 `json:"postCount,omitempty"`
	PeerCount       *int64 `json:"peerCount,omitempty"`
}

// InstanceHealth stores connectivity, delivery failure tracking, and instance metadata for a federated domain.
type InstanceHealth struct {
	Domain          string `json:"domain"`
	Status          string `json:"status"`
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

// BlockedDomainMeta stores metadata for a blacklisted federated domain.
type BlockedDomainMeta struct {
	Domain    string `json:"domain"`
	Reason    string `json:"reason,omitempty"`
	BlockedAt int64  `json:"blockedAt,omitempty"`
}

// PendingFollow represents a pending follow request awaiting manual approval.
type PendingFollow struct {
	Domain     string `json:"domain"`
	ActorID    string `json:"actorId,omitempty"`
	InboxURL   string `json:"inboxUrl,omitempty"`
	ActivityID string `json:"activityId,omitempty"`
	Object     string `json:"object,omitempty"`
}

const recordDeliveryFailureScript = `
local fails = redis.call('HINCRBY', KEYS[1], 'fail_count', 1)
redis.call('HSET', KEYS[1], 'last_error', ARGV[1], 'last_failed_at', ARGV[2], 'last_checked_at', ARGV[2])
redis.call('HSETNX', KEYS[1], 'first_failed_at', ARGV[2])
if fails >= tonumber(ARGV[3]) then
  redis.call('HSET', KEYS[1], 'status', 'unreachable')
end
return fails
`

const recordProbeFailureScript = `
local fails = redis.call('HINCRBY', KEYS[1], 'fail_count', 1)
redis.call('HSET', KEYS[1], 'status', 'unreachable', 'last_error', ARGV[1], 'last_failed_at', ARGV[2], 'last_checked_at', ARGV[2])
redis.call('HSETNX', KEYS[1], 'first_failed_at', ARGV[2])
return fails
`

// NormalizeDomain trims whitespace, removes scheme/path, and lowercases a domain string.
func NormalizeDomain(raw string) string {
	d := strings.TrimSpace(strings.ToLower(raw))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	if idx := strings.IndexByte(d, '/'); idx != -1 {
		d = d[:idx]
	}
	d = strings.TrimSpace(d)
	return d
}

// RecordDeliverySuccess marks a domain as online after a successful activity delivery.
func RecordDeliverySuccess(redisClient *redis.Client, domain string) error {
	if redisClient == nil || domain == "" {
		return nil
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	key := "relay:health:" + domain
	pipe := redisClient.Pipeline()
	pipe.HSet(context.TODO(), key,
		"status", HealthStatusOnline,
		"fail_count", 0,
		"last_error", "",
		"last_success_at", now,
		"last_checked_at", now,
	)
	pipe.HDel(context.TODO(), key, "first_failed_at")
	_, err := pipe.Exec(context.TODO())
	return err
}

// RecordDeliveryFailure increments the failure count for a domain and marks it unreachable
// once consecutive failures reach threshold.
func RecordDeliveryFailure(redisClient *redis.Client, domain string, errMsg string, threshold int) error {
	if redisClient == nil || domain == "" {
		return nil
	}
	if threshold < 1 {
		threshold = 3
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	return redisClient.Eval(
		context.TODO(),
		recordDeliveryFailureScript,
		[]string{"relay:health:" + domain},
		truncateError(errMsg),
		now,
		threshold,
	).Err()
}

// RecordHealthCheckResult records the result of an active connectivity check.
// Active probe failures immediately mark the domain as unreachable.
func RecordHealthCheckResult(redisClient *redis.Client, domain string, reachable bool, errMsg string) error {
	if redisClient == nil || domain == "" {
		return nil
	}
	if reachable {
		return RecordDeliverySuccess(redisClient, domain)
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	return redisClient.Eval(
		context.TODO(),
		recordProbeFailureScript,
		[]string{"relay:health:" + domain},
		truncateError(errMsg),
		now,
	).Err()
}

// SaveInstanceMeta persists discovered software/version/count metadata on relay:health:<domain>.
func SaveInstanceMeta(redisClient *redis.Client, domain string, meta *InstanceMeta) error {
	if redisClient == nil || domain == "" || meta == nil {
		return nil
	}
	fields := make(map[string]interface{})
	if s := strings.TrimSpace(meta.Software); s != "" {
		fields["software"] = truncateString(s, 64)
	}
	if v := strings.TrimSpace(meta.SoftwareVersion); v != "" {
		fields["software_version"] = truncateString(v, 64)
	}
	if n := strings.TrimSpace(meta.NodeName); n != "" {
		fields["node_name"] = truncateString(n, 120)
	}
	if icon := strings.TrimSpace(meta.IconURL); icon != "" {
		fields["icon_url"] = truncateString(icon, 512)
	}
	if meta.UserCount != nil && *meta.UserCount >= 0 {
		fields["user_count"] = strconv.FormatInt(*meta.UserCount, 10)
	}
	if meta.PostCount != nil && *meta.PostCount >= 0 {
		fields["post_count"] = strconv.FormatInt(*meta.PostCount, 10)
	}
	if meta.PeerCount != nil && *meta.PeerCount >= 0 {
		fields["peer_count"] = strconv.FormatInt(*meta.PeerCount, 10)
	}
	if len(fields) == 0 {
		return nil
	}
	return redisClient.HSet(context.TODO(), "relay:health:"+domain, fields).Err()
}

// SaveInstanceFavicon caches a discovered favicon binary and content type in Redis.
func SaveInstanceFavicon(redisClient *redis.Client, domain string, contentType string, data []byte) error {
	if redisClient == nil || domain == "" || len(data) == 0 {
		return nil
	}
	ctx := context.TODO()
	key := "relay:favicon:" + domain
	pipe := redisClient.Pipeline()
	pipe.HSet(ctx, key, "content_type", strings.TrimSpace(contentType), "data", data)
	pipe.Expire(ctx, key, 24*time.Hour)
	_, err := pipe.Exec(ctx)
	return err
}

// LoadInstanceFavicon retrieves a cached favicon binary and content type from Redis.
func LoadInstanceFavicon(redisClient *redis.Client, domain string) (contentType string, data []byte, found bool) {
	if redisClient == nil || domain == "" {
		return "", nil, false
	}
	ctx := context.TODO()
	key := "relay:favicon:" + domain
	pipe := redisClient.Pipeline()
	ctCmd := pipe.HGet(ctx, key, "content_type")
	dataCmd := pipe.HGet(ctx, key, "data")
	_, _ = pipe.Exec(ctx)

	ct, err1 := ctCmd.Result()
	raw, err2 := dataCmd.Bytes()
	if err1 != nil || err2 != nil || len(raw) == 0 {
		return "", nil, false
	}
	return ct, raw, true
}

func parseOptionalInt64(raw string) *int64 {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v < 0 {
		return nil
	}
	return &v
}

// LoadInstanceHealthMap fetches health status and metadata records for the specified domains in one pipeline.
func LoadInstanceHealthMap(redisClient *redis.Client, domains []string) (map[string]InstanceHealth, error) {
	result := make(map[string]InstanceHealth, len(domains))
	if redisClient == nil || len(domains) == 0 {
		return result, nil
	}

	pipe := redisClient.Pipeline()
	healthCmds := make([]*redis.SliceCmd, len(domains))
	statCmds := make([]*redis.StringCmd, len(domains))
	favCmds := make([]*redis.IntCmd, len(domains))
	subJoinCmds := make([]*redis.StringCmd, len(domains))
	folJoinCmds := make([]*redis.StringCmd, len(domains))
	for i, domain := range domains {
		healthCmds[i] = pipe.HMGet(context.TODO(), "relay:health:"+domain,
			"status", "fail_count", "last_error", "first_failed_at", "last_failed_at", "last_success_at", "last_checked_at",
			"software", "software_version", "node_name", "icon_url", "user_count", "post_count", "peer_count")
		statCmds[i] = pipe.HGet(context.TODO(), "relay:statistics:"+domain, "last_error")
		favCmds[i] = pipe.Exists(context.TODO(), "relay:favicon:"+domain)
		subJoinCmds[i] = pipe.HGet(context.TODO(), "relay:subscription:"+domain, "joined_at")
		folJoinCmds[i] = pipe.HGet(context.TODO(), "relay:follower:"+domain, "joined_at")
	}
	_, _ = pipe.Exec(context.TODO())

	for i, domain := range domains {
		values, _ := healthCmds[i].Result()
		status := sliceStringValue(values, 0)
		if status == "" {
			status = HealthStatusUnknown
		}
		failCount, _ := strconv.Atoi(sliceStringValue(values, 1))
		lastErr := sliceStringValue(values, 2)
		if lastErr == "" {
			if statErr, err := statCmds[i].Result(); err == nil && statErr != "" {
				lastErr = statErr
			}
		}
		firstFailedAt, _ := strconv.ParseInt(sliceStringValue(values, 3), 10, 64)
		lastFailedAt, _ := strconv.ParseInt(sliceStringValue(values, 4), 10, 64)
		lastSuccessAt, _ := strconv.ParseInt(sliceStringValue(values, 5), 10, 64)
		lastCheckedAt, _ := strconv.ParseInt(sliceStringValue(values, 6), 10, 64)
		favExists, _ := favCmds[i].Result()
		var joinedAt int64
		if rawSubJoin, err := subJoinCmds[i].Result(); err == nil && rawSubJoin != "" {
			joinedAt, _ = strconv.ParseInt(rawSubJoin, 10, 64)
		}
		if joinedAt == 0 {
			if rawFolJoin, err := folJoinCmds[i].Result(); err == nil && rawFolJoin != "" {
				joinedAt, _ = strconv.ParseInt(rawFolJoin, 10, 64)
			}
		}

		result[domain] = InstanceHealth{
			Domain:          domain,
			Status:          status,
			FailCount:       failCount,
			LastError:       lastErr,
			FirstFailedAt:   firstFailedAt,
			LastFailedAt:    lastFailedAt,
			LastSuccessAt:   lastSuccessAt,
			LastCheckedAt:   lastCheckedAt,
			JoinedAt:        joinedAt,
			Software:        sliceStringValue(values, 7),
			SoftwareVersion: sliceStringValue(values, 8),
			NodeName:        sliceStringValue(values, 9),
			IconURL:         sliceStringValue(values, 10),
			HasFavicon:      favExists > 0,
			UserCount:       parseOptionalInt64(sliceStringValue(values, 11)),
			PostCount:       parseOptionalInt64(sliceStringValue(values, 12)),
			PeerCount:       parseOptionalInt64(sliceStringValue(values, 13)),
		}
	}

	return result, nil
}

// SetBlockedDomainWithMeta blocks a domain and persists optional reason and timestamp.
func (config *RelayState) SetBlockedDomainWithMeta(domain string, reason string) {
	domain = NormalizeDomain(domain)
	if domain == "" {
		return
	}
	now := strconv.FormatInt(time.Now().Unix(), 10)
	pipe := config.RedisClient.Pipeline()
	pipe.HSet(context.TODO(), "relay:config:blockedDomain", domain, "1")
	pipe.HSet(context.TODO(), "relay:block_meta:"+domain,
		"reason", strings.TrimSpace(reason),
		"blocked_at", now,
	)
	_, _ = pipe.Exec(context.TODO())
	config.refresh()
}

// LoadBlockedDomainsWithMeta returns all blocked domains sorted alphabetically with metadata.
func (config *RelayState) LoadBlockedDomainsWithMeta() ([]BlockedDomainMeta, error) {
	domains := config.BlockedDomainsSnapshot()
	sort.Strings(domains)
	if len(domains) == 0 {
		return []BlockedDomainMeta{}, nil
	}

	pipe := config.RedisClient.Pipeline()
	cmds := make([]*redis.SliceCmd, len(domains))
	for i, domain := range domains {
		cmds[i] = pipe.HMGet(context.TODO(), "relay:block_meta:"+domain, "reason", "blocked_at")
	}
	if _, err := pipe.Exec(context.TODO()); err != nil && err != redis.Nil {
		return nil, err
	}

	result := make([]BlockedDomainMeta, 0, len(domains))
	for i, domain := range domains {
		values, _ := cmds[i].Result()
		blockedAt, _ := strconv.ParseInt(sliceStringValue(values, 1), 10, 64)
		result = append(result, BlockedDomainMeta{
			Domain:    domain,
			Reason:    sliceStringValue(values, 0),
			BlockedAt: blockedAt,
		})
	}
	return result, nil
}

// ListPendingFollows returns all pending follow requests sorted by domain.
func (config *RelayState) ListPendingFollows() ([]PendingFollow, error) {
	keys, err := RedisScanKeys(config.RedisClient, "relay:pending:*")
	if err != nil {
		return nil, err
	}
	if len(keys) == 0 {
		return []PendingFollow{}, nil
	}

	pipe := config.RedisClient.Pipeline()
	cmds := make([]*redis.SliceCmd, len(keys))
	for i, key := range keys {
		cmds[i] = pipe.HMGet(context.TODO(), key, "actor", "inbox_url", "activity_id", "object")
	}
	if _, err := pipe.Exec(context.TODO()); err != nil && err != redis.Nil {
		return nil, err
	}

	result := make([]PendingFollow, 0, len(keys))
	for i, key := range keys {
		values, _ := cmds[i].Result()
		result = append(result, PendingFollow{
			Domain:     strings.TrimPrefix(key, "relay:pending:"),
			ActorID:    sliceStringValue(values, 0),
			InboxURL:   sliceStringValue(values, 1),
			ActivityID: sliceStringValue(values, 2),
			Object:     sliceStringValue(values, 3),
		})
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].Domain < result[j].Domain
	})
	return result, nil
}

func truncateError(msg string) string {
	return truncateString(msg, 300)
}

func truncateString(msg string, maxLen int) string {
	msg = strings.TrimSpace(msg)
	if len(msg) > maxLen {
		return msg[:maxLen]
	}
	return msg
}
