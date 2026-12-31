package api

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/yukimochi/Activity-Relay/models"
)

var (
	healthCheckClient  *http.Client
	healthCheckRunning atomic.Bool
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

func probeURL(ctx context.Context, targetURL string, accept string) (bool, string) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return false, err.Error()
	}
	req.Header.Set("User-Agent", healthCheckUserAgent())
	if accept != "" {
		req.Header.Set("Accept", accept)
	}

	resp, err := getHealthCheckClient().Do(req)
	if err != nil {
		return false, err.Error()
	}
	defer func() {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		resp.Body.Close()
	}()

	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return true, ""
	}
	return false, fmt.Sprintf("HTTP %d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
}

// probeInstance checks whether a federated instance is still reachable and serving ActivityPub/NodeInfo.
func probeInstance(ctx context.Context, domain string, actorID string) (bool, string) {
	nodeinfoURL := "https://" + domain + "/.well-known/nodeinfo"
	ok, errMsg := probeURL(ctx, nodeinfoURL, "application/json")
	if ok {
		return true, ""
	}

	if actorID != "" {
		actorOK, actorErr := probeURL(ctx, actorID, "application/activity+json, application/ld+json")
		if actorOK {
			return true, ""
		}
		if actorErr != "" {
			errMsg = actorErr
		}
	}

	return false, errMsg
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

	probeCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
	defer cancel()

	ok, errMsg := probeInstance(probeCtx, domain, actorID)
	_ = models.RecordHealthCheckResult(RelayState.RedisClient, domain, ok, errMsg)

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
				probeCtx, cancel := context.WithTimeout(ctx, 12*time.Second)
				ok, errMsg := probeInstance(probeCtx, target.Domain, target.ActorID)
				cancel()

				_ = models.RecordHealthCheckResult(RelayState.RedisClient, target.Domain, ok, errMsg)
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

// StartPeriodicHealthChecker runs background connectivity checks on the given interval.
func StartPeriodicHealthChecker(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		return
	}
	logrus.Infof("Periodic federation health check enabled (interval: %s)", interval)
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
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
