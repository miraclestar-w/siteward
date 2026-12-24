# Security Policy

## Supported Versions

| Version | Supported |
| :--- | :--- |
| `1.x` | Yes |
| `< 1.0` | No |

## Reporting a Vulnerability

Please **do not** open a public GitHub Issue for security vulnerabilities.

Instead, report vulnerabilities privately via GitHub Security Advisories:
- https://github.com/miraclestar-w/siteward/security/advisories/new

Please include:
1. Affected version / commit SHA and deployment mode (`SEED_DEMO`, `ENABLE_TELEMETRY`, SSO, reverse proxy).
2. Clear reproduction steps or proof-of-concept request.
3. Expected security boundary vs. observed behavior.

We aim to acknowledge reports within **48 hours** and release a patched version as soon as verified.

## Production Security Checklist

Before exposing SiteWard outside an internal network:
- Set `ENV=production`, `SEED_DEMO=false`, and `DEMO_NO_AUTH=false`.
- Provide strong, unique values for `PG_PASSWORD`, `JWT_SECRET` (>= 32 chars), `CLUSTER_PEER_SECRET`, and `BOOTSTRAP_ADMIN_PASSWORD`.
- Restrict `ALLOWED_ORIGINS` to your exact HTTPS origin(s) and terminate TLS in front of `siteward-web`.
- Keep `ALLOW_PRIVATE_WEBHOOKS=false` unless webhooks intentionally target internal enterprise networks.
- Configure `BACKUP_ENCRYPTION_KEY` when storing off-site backups.
