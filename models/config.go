package models

import (
	"context"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
	"github.com/yukimochi/machinery-v1/v1"
	"github.com/yukimochi/machinery-v1/v1/config"
)

// RelayConfig contains valid configuration.
type RelayConfig struct {
	actorKey             *rsa.PrivateKey
	domain               *url.URL
	redisClient          *redis.Client
	redisURL             string
	serverBind           string
	serviceName          string
	serviceSummary       string
	serviceIconURL       *url.URL
	serviceImageURL      *url.URL
	jobConcurrency       int
	outboundBlockedCIDRs []netip.Prefix
	outboundTransport    *http.Transport
	adminPassword        string
	adminPath            string
	adminAllowedCIDRs    []netip.Prefix
	adminTrustProxy      bool
	adminMaxAttempts      int
	adminBanDuration      time.Duration
	manuallyAcceptDefault bool
	hasManuallyAcceptCfg  bool
	unreachableThreshold  int
	healthCheckInterval   time.Duration
}

// NewRelayConfig create valid RelayConfig from viper configuration.
func NewRelayConfig() (*RelayConfig, error) {
	if err := viper.BindEnv("OUTBOUND_BLOCKED_CIDRS"); err != nil {
		return nil, err
	}
	if err := viper.BindEnv("ADMIN_PASSWORD"); err != nil {
		return nil, err
	}
	if err := viper.BindEnv("ADMIN_PATH"); err != nil {
		return nil, err
	}
	if err := viper.BindEnv("ADMIN_ALLOWED_CIDRS"); err != nil {
		return nil, err
	}
	if err := viper.BindEnv("ADMIN_TRUST_PROXY"); err != nil {
		return nil, err
	}
	if err := viper.BindEnv("ADMIN_MAX_ATTEMPTS"); err != nil {
		return nil, err
	}
	if err := viper.BindEnv("ADMIN_BAN_DURATION"); err != nil {
		return nil, err
	}
	if err := viper.BindEnv("MANUALLY_ACCEPT"); err != nil {
		return nil, err
	}
	if err := viper.BindEnv("UNREACHABLE_THRESHOLD"); err != nil {
		return nil, err
	}
	if err := viper.BindEnv("HEALTH_CHECK_INTERVAL"); err != nil {
		return nil, err
	}
	domain, err := url.ParseRequestURI("https://" + viper.GetString("RELAY_DOMAIN"))
	if err != nil {
		return nil, errors.New("RELAY_DOMAIN: " + err.Error())
	}

	iconURL, err := url.ParseRequestURI(viper.GetString("RELAY_ICON"))
	if err != nil {
		logrus.Warn("RELAY_ICON: INVALID OR EMPTY. THIS COLUMN IS DISABLED.")
		iconURL = nil
	}

	imageURL, err := url.ParseRequestURI(viper.GetString("RELAY_IMAGE"))
	if err != nil {
		logrus.Warn("RELAY_IMAGE: INVALID OR EMPTY. THIS COLUMN IS DISABLED.")
		imageURL = nil
	}

	outboundBlockedCIDRs, err := parseOutboundBlockedCIDRs(viper.GetString("OUTBOUND_BLOCKED_CIDRS"))
	if err != nil {
		return nil, err
	}

	adminAllowedCIDRs, err := parseAdminAllowedCIDRs(viper.GetString("ADMIN_ALLOWED_CIDRS"))
	if err != nil {
		return nil, err
	}

	jobConcurrency := viper.GetInt("JOB_CONCURRENCY")
	if jobConcurrency < 1 {
		return nil, errors.New("JOB_CONCURRENCY IS 0 OR EMPTY. SHOULD BE SET MORE THAN 1")
	}

	privateKey, err := readPrivateKeyRSA(viper.GetString("ACTOR_PEM"))
	if err != nil {
		return nil, errors.New("ACTOR_PEM: " + err.Error())
	}

	redisURL := viper.GetString("REDIS_URL")
	redisOption, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, errors.New("REDIS_URL: " + err.Error())
	}
	redisClient := redis.NewClient(redisOption)
	err = redisClient.Ping(context.TODO()).Err()
	if err != nil {
		return nil, errors.New("REDIS_URL: " + err.Error())
	}

	serverBind := viper.GetString("RELAY_BIND")

	unreachableThreshold := viper.GetInt("UNREACHABLE_THRESHOLD")
	if unreachableThreshold < 1 {
		unreachableThreshold = 3
	}

	healthCheckInterval := 10 * time.Minute
	if rawInterval := strings.TrimSpace(viper.GetString("HEALTH_CHECK_INTERVAL")); rawInterval != "" {
		if rawInterval == "0" || rawInterval == "off" || rawInterval == "disabled" {
			healthCheckInterval = 0
		} else if parsed, err := time.ParseDuration(rawInterval); err == nil && parsed >= time.Minute {
			healthCheckInterval = parsed
		} else if err == nil && parsed > 0 && parsed < time.Minute {
			logrus.Warn("HEALTH_CHECK_INTERVAL: MINIMUM IS 1m, CLAMPING TO 1m.")
			healthCheckInterval = time.Minute
		} else {
			logrus.Warn("HEALTH_CHECK_INTERVAL: INVALID VALUE, USING DEFAULT 10m.")
		}
	}

	adminPassword := viper.GetString("ADMIN_PASSWORD")
	adminPath, err := resolveAdminPath(viper.GetString("ADMIN_PATH"), domain.Host, adminPassword)
	if err != nil {
		return nil, err
	}

	adminMaxAttempts := viper.GetInt("ADMIN_MAX_ATTEMPTS")
	if adminMaxAttempts < 1 {
		adminMaxAttempts = 5
	}

	adminBanDuration := 30 * time.Minute
	if rawBan := strings.TrimSpace(viper.GetString("ADMIN_BAN_DURATION")); rawBan != "" {
		if parsed, err := time.ParseDuration(rawBan); err == nil && parsed > 0 {
			adminBanDuration = parsed
		} else {
			logrus.Warn("ADMIN_BAN_DURATION: INVALID VALUE, USING DEFAULT 30m.")
		}
	}

	relayConfig := &RelayConfig{
		actorKey:              privateKey,
		domain:                domain,
		redisClient:           redisClient,
		redisURL:              redisURL,
		serverBind:            serverBind,
		serviceName:           viper.GetString("RELAY_SERVICENAME"),
		serviceSummary:        viper.GetString("RELAY_SUMMARY"),
		serviceIconURL:        iconURL,
		serviceImageURL:       imageURL,
		jobConcurrency:        jobConcurrency,
		outboundBlockedCIDRs:  outboundBlockedCIDRs,
		adminPassword:         adminPassword,
		adminPath:             adminPath,
		adminAllowedCIDRs:     adminAllowedCIDRs,
		adminTrustProxy:       viper.GetBool("ADMIN_TRUST_PROXY"),
		adminMaxAttempts:      adminMaxAttempts,
		adminBanDuration:      adminBanDuration,
		manuallyAcceptDefault: viper.GetBool("MANUALLY_ACCEPT"),
		hasManuallyAcceptCfg:  viper.IsSet("MANUALLY_ACCEPT"),
		unreachableThreshold:  unreachableThreshold,
		healthCheckInterval:   healthCheckInterval,
	}
	relayConfig.outboundTransport = newOutboundHTTPTransport(outboundBlockedCIDRs)
	httpClient = relayConfig.OutboundHTTPClient(10 * time.Second)
	return relayConfig, nil
}

// ServerBind is API Server's bind interface definition.
func (relayConfig *RelayConfig) ServerBind() string {
	return relayConfig.serverBind
}

// ServerHostname is API Server's hostname definition.
func (relayConfig *RelayConfig) ServerHostname() *url.URL {
	return relayConfig.domain
}

// ServerServiceName is API Server's servername definition.
func (relayConfig *RelayConfig) ServerServiceName() string {
	return relayConfig.serviceName
}

// ServiceSummary returns the configured relay summary.
func (relayConfig *RelayConfig) ServiceSummary() string {
	return relayConfig.serviceSummary
}

// ServiceIconURL returns the configured relay icon URL string, or empty if unset.
func (relayConfig *RelayConfig) ServiceIconURL() string {
	if relayConfig.serviceIconURL == nil {
		return ""
	}
	return relayConfig.serviceIconURL.String()
}

// ServiceImageURL returns the configured relay header image URL string, or empty if unset.
func (relayConfig *RelayConfig) ServiceImageURL() string {
	if relayConfig.serviceImageURL == nil {
		return ""
	}
	return relayConfig.serviceImageURL.String()
}

// AdminPassword returns the configured password for the web admin panel.
func (relayConfig *RelayConfig) AdminPassword() string {
	return relayConfig.adminPassword
}

// AdminPath returns the hidden URL prefix for the web admin panel, or empty when disabled.
func (relayConfig *RelayConfig) AdminPath() string {
	return relayConfig.adminPath
}

// AdminAllowedCIDRs returns the optional IP/CIDR allowlist for accessing the admin panel.
func (relayConfig *RelayConfig) AdminAllowedCIDRs() []netip.Prefix {
	return relayConfig.adminAllowedCIDRs
}

// AdminTrustProxy reports whether proxy headers (X-Real-IP / X-Forwarded-For / CF-Connecting-IP) should be trusted.
func (relayConfig *RelayConfig) AdminTrustProxy() bool {
	return relayConfig.adminTrustProxy
}

// AdminMaxAttempts returns the number of consecutive failed auth attempts before an IP ban.
func (relayConfig *RelayConfig) AdminMaxAttempts() int {
	if relayConfig.adminMaxAttempts < 1 {
		return 5
	}
	return relayConfig.adminMaxAttempts
}

// AdminBanDuration returns the base IP lockout duration after exceeding AdminMaxAttempts.
func (relayConfig *RelayConfig) AdminBanDuration() time.Duration {
	if relayConfig.adminBanDuration <= 0 {
		return 30 * time.Minute
	}
	return relayConfig.adminBanDuration
}

func resolveAdminPath(rawPath string, host string, adminPassword string) (string, error) {
	if strings.TrimSpace(adminPassword) == "" {
		return "", nil
	}
	p := strings.TrimSpace(rawPath)
	if p == "" {
		// Derive a deterministic, unguessable hidden path when ADMIN_PATH is not explicitly set.
		sum := sha256.Sum256([]byte("activity-relay-admin-path:" + host + ":" + adminPassword))
		return "/manage-" + hex.EncodeToString(sum[:8]), nil
	}
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = strings.TrimRight(p, "/")
	if p == "" || strings.ContainsAny(p, " \t\r\n?#\\") || strings.Contains(p, "..") {
		return "", errors.New("ADMIN_PATH is invalid")
	}
	reserved := []string{"/actor", "/inbox", "/api", "/assets", "/.well-known", "/nodeinfo"}
	for _, r := range reserved {
		if p == r || strings.HasPrefix(p, r+"/") {
			return "", fmt.Errorf("ADMIN_PATH %q conflicts with reserved route %q", p, r)
		}
	}
	return p, nil
}

func parseAdminAllowedCIDRs(value string) ([]netip.Prefix, error) {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil, nil
	}
	var prefixes []netip.Prefix
	for _, item := range strings.Split(trimmed, ",") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if strings.Contains(item, "/") {
			prefix, err := netip.ParsePrefix(item)
			if err != nil {
				return nil, fmt.Errorf("invalid ADMIN_ALLOWED_CIDRS entry %q: %w", item, err)
			}
			if prefix.Addr().Is4In6() && prefix.Bits() >= 96 {
				prefix = netip.PrefixFrom(prefix.Addr().Unmap(), prefix.Bits()-96)
			}
			prefixes = append(prefixes, prefix.Masked())
		} else {
			addr, err := netip.ParseAddr(item)
			if err != nil {
				return nil, fmt.Errorf("invalid ADMIN_ALLOWED_CIDRS IP %q: %w", item, err)
			}
			addr = addr.Unmap()
			prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
		}
	}
	return prefixes, nil
}

// UnreachableThreshold returns the consecutive failure count required to mark an instance unreachable.
func (relayConfig *RelayConfig) UnreachableThreshold() int {
	if relayConfig.unreachableThreshold < 1 {
		return 3
	}
	return relayConfig.unreachableThreshold
}

// HealthCheckInterval returns the interval for periodic background health checks (0 disables it).
func (relayConfig *RelayConfig) HealthCheckInterval() time.Duration {
	return relayConfig.healthCheckInterval
}

// ManuallyAcceptDefault returns the configured initial manual-approval setting (default false: auto-accept).
func (relayConfig *RelayConfig) ManuallyAcceptDefault() bool {
	return relayConfig.manuallyAcceptDefault
}

// HasManuallyAcceptDefault reports whether MANUALLY_ACCEPT was explicitly set in config/env.
func (relayConfig *RelayConfig) HasManuallyAcceptDefault() bool {
	return relayConfig.hasManuallyAcceptCfg
}

// JobConcurrency is API Worker's jobConcurrency definition.
func (relayConfig *RelayConfig) JobConcurrency() int {
	return relayConfig.jobConcurrency
}

// ActorKey is API Worker's HTTPSignature private key.
func (relayConfig *RelayConfig) ActorKey() *rsa.PrivateKey {
	return relayConfig.actorKey
}

// RedisClient is return redis client from RelayConfig.
func (relayConfig *RelayConfig) RedisClient() *redis.Client {
	return relayConfig.redisClient
}

// DumpWelcomeMessage provide build and config information string.
func (relayConfig *RelayConfig) DumpWelcomeMessage(moduleName string, version string) string {
	adminInfo := "disabled"
	if relayConfig.adminPath != "" {
		adminInfo = relayConfig.domain.String() + relayConfig.adminPath
	}
	return fmt.Sprintf(`Welcome to Activity-Relay %s - %s
 - Configuration
RELAY NAME      : %s
RELAY DOMAIN    : %s
REDIS URL       : %s
BIND ADDRESS    : %s
JOB_CONCURRENCY : %s
ADMIN PANEL     : %s
`, version, moduleName, relayConfig.serviceName, relayConfig.domain.Host, relayConfig.redisURL, relayConfig.serverBind, strconv.Itoa(relayConfig.jobConcurrency), adminInfo)
}

// NewMachineryServer create Redis backed Machinery Server from RelayConfig.
func NewMachineryServer(globalConfig *RelayConfig) (*machinery.Server, error) {
	cnf := &config.Config{
		Broker:          globalConfig.redisURL,
		DefaultQueue:    "relay",
		ResultBackend:   globalConfig.redisURL,
		ResultsExpireIn: 1,
	}
	newServer, err := machinery.NewServer(cnf)

	return newServer, err
}
