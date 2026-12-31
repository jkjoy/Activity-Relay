# Activity Relay Server

## Yet another powerful customizable ActivityPub relay server written in Go.

[![GitHub Actions](https://github.com/yukimochi/activity-relay/workflows/Test/badge.svg)](https://github.com/yukimochi/Activity-Relay)
[![codecov](https://codecov.io/gh/yukimochi/Activity-Relay/branch/master/graph/badge.svg)](https://codecov.io/gh/yukimochi/Activity-Relay)

![Powered by Ayame](docs/ayame.png)

## Packages

 - `github.com/yukimochi/Activity-Relay`
 - `github.com/yukimochi/Activity-Relay/api`
 - `github.com/yukimochi/Activity-Relay/deliver`
 - `github.com/yukimochi/Activity-Relay/control`
 - `github.com/yukimochi/Activity-Relay/models`

## Requirements

 - [Redis](https://github.com/redis/redis)

## Run

### API Server

```bash
relay --config /path/to/config.yml server
```

### Job Worker

```bash
relay --config /path/to/config.yml worker
```

### CLI Management Utility

```bash
relay --config /path/to/config.yml control
```

## Config

### YAML Format

```yaml config.yml
ACTOR_PEM: /var/lib/relay/actor.pem
REDIS_URL: redis://redis:6379

RELAY_BIND: 0.0.0.0:8080
RELAY_DOMAIN: relay.toot.yukimochi.jp
RELAY_SERVICENAME: YUKIMOCHI Toot Relay Service
JOB_CONCURRENCY: 50
# RELAY_SUMMARY: |

# RELAY_ICON: https://
# RELAY_IMAGE: https://
# OUTBOUND_BLOCKED_CIDRS: 203.0.113.10/32,198.51.100.0/24
# ADMIN_PASSWORD: change-me-strong-password
# UNREACHABLE_THRESHOLD: 3
# HEALTH_CHECK_INTERVAL: 30m
```

### Environment Variable

 **Optional** : When config file not exist, use environment variables.

 - ACTOR_PEM
 - REDIS_URL
 - RELAY_BIND
 - RELAY_DOMAIN
 - RELAY_SERVICENAME
 - JOB_CONCURRENCY
 - RELAY_SUMMARY
 - RELAY_ICON
 - RELAY_IMAGE
 - OUTBOUND_BLOCKED_CIDRS (optional; comma-separated CIDRs; configurable via YAML or environment variable)
 - ADMIN_PASSWORD (optional; enables the web management panel at `/admin` when set)
 - UNREACHABLE_THRESHOLD (optional; consecutive delivery failures before marking an instance unreachable, default `3`)
 - HEALTH_CHECK_INTERVAL (optional; periodic connectivity probe interval such as `30m` or `0` to disable, default `30m`)

## Web Frontend & Admin Panel

- **Public Federation List (`/`)**: Displays relay subscription addresses and searchable lists of joined (online) instances, unreachable instances, and blacklisted instances. Public JSON API is available at `GET /api/public/status`.
- **Management Panel (`/admin`)**: Password-protected via `ADMIN_PASSWORD` (cookie session or `Authorization: Bearer <ADMIN_PASSWORD>`). Supports:
  - Active connectivity probing (single instance or full scan)
  - Deleting individual or selected invalid/unreachable instances, plus one-click pruning of all unreachable instances
  - Blocking/banning undesirable federated domains with reason (automatically removes active subscriptions/followers and blocks future follow & relay activities) and unblocking
  - Toggling limited domains, approving/rejecting pending follow requests, and updating `person-only` / `manually-accept` settings

## How to Use Relay (for Relay Customers)

### Mastodon, Misskey and their forks

Subscribe this inbox `https://<your-relay-server-address>/inbox`

### Pleroma and their forks

Follow this actor `https://<your-relay-server-address>/actor`

## [Document](https://github.com/yukimochi/Activity-Relay/wiki)

See [GitHub wiki](https://github.com/yukimochi/Activity-Relay/wiki) to build / install / control relay.

## License

GNU AFFERO GENERAL PUBLIC LICENSE

## Project Sponsors

Thank you for your support!

### Monthly Donation

- [Patreon](https://www.patreon.com/yukimochi)
- [pixivFANBOX](https://yukimochi.fanbox.cc)
- [fantia](https://fantia.jp/fanclubs/11264)

**[My Donor List](https://relay.toot.yukimochi.jp#patreon-list)**

### Open Source Support Program

- [JetBrains for Open Source](https://jb.gg/OpenSourceSupport)
