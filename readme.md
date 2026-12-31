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
# ADMIN_PATH: /secret-panel-9x7k
# ADMIN_ALLOWED_CIDRS: 127.0.0.1/32,10.0.0.0/8
# ADMIN_TRUST_PROXY: false
# ADMIN_MAX_ATTEMPTS: 5
# ADMIN_BAN_DURATION: 30m
# MANUALLY_ACCEPT: false
# UNREACHABLE_THRESHOLD: 3
# HEALTH_CHECK_INTERVAL: 10m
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
 - ADMIN_PASSWORD (optional; enables the hidden web management panel when set)
 - ADMIN_PATH (optional; custom secret URL prefix such as `/secret-panel-9x7k`; if unset, a deterministic unguessable `/manage-<16-hex>` path is derived and logged on startup; `/admin` returns 404)
 - ADMIN_ALLOWED_CIDRS (optional; comma-separated IPs/CIDRs allowed to access the admin panel; all other IPs receive `404`)
 - ADMIN_TRUST_PROXY (optional; set `true` only behind a trusted reverse proxy so `CF-Connecting-IP`/`X-Real-IP`/`X-Forwarded-For` are honored; default `false` uses `RemoteAddr` to prevent IP spoofing)
 - ADMIN_MAX_ATTEMPTS (optional; consecutive failed login or Bearer auth attempts before banning the IP, default `5`)
 - ADMIN_BAN_DURATION (optional; base lockout duration for brute-force IP bans, escalates on repeat strikes, default `30m`)
 - MANUALLY_ACCEPT (optional; initial join approval policy when not yet set in Redis; default `false` allows instances to join automatically without approval; can also be toggled live in the admin panel)
 - UNREACHABLE_THRESHOLD (optional; consecutive delivery failures before marking an instance unreachable, default `3`)
 - HEALTH_CHECK_INTERVAL (optional; periodic connectivity probe interval such as `5m`, `10m`, `1h`, or `0` to disable, default `10m`, min `1m`; can also be changed live in the admin panel)

## Web Frontend & Hidden Admin Panel

- **Public Federation List (`/`)**: Displays relay subscription addresses and searchable lists of joined (online) instances, unreachable instances, and blacklisted instances. Contains **no link** to the admin panel. Public JSON API is available at `GET /api/public/status`.
- **Hidden Management Panel (`<ADMIN_PATH>`)**:
  - Completely hidden from `/` and `/assets/`; probing `/admin` or `/api/admin/*` returns `404`.
  - Protected by `ADMIN_PASSWORD` (HttpOnly `SameSite=Strict` cookie scoped strictly to `<ADMIN_PATH>`, or `Authorization: Bearer <ADMIN_PASSWORD>`), optional IP allowlist (`ADMIN_ALLOWED_CIDRS`), `Referrer-Policy: no-referrer`, and `X-Robots-Tag: noindex, nofollow`.
  - **Brute-force protection**: Redis-backed progressive per-IP lockout (default 5 failures → 30m → 2h → 24h), global distributed brute-force circuit breaker, and 500ms failure delay on both login and Bearer token failures.
  - Supports active connectivity probing, deleting individual/selected unreachable instances, one-click pruning of all unreachable instances, blocking/unblocking bad federated domains with reason (auto-unfollowing & blocking relay traffic), toggling limited domains, approving/rejecting pending follow requests, and updating `person-only` / `manually-accept` settings.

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
