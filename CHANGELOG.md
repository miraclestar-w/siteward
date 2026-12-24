# Changelog

All notable changes to **SiteWard** will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.0.1] - 2026-12-24

### Added
- **Versioned Releases & Multi-Platform Binaries**: Extended `.github/workflows/ci-build.yml` to trigger on `v*` tags, publishing semantic version tags (`vX.Y.Z`, `X.Y`) to GHCR alongside cross-compiled `linux/amd64`, `linux/arm64`, and `darwin/arm64` binaries (`siteward-api-lite` / `siteward-api-full`) with `SHA256SUMS.txt`.
- **Open-Source Community Baseline**: Added `NOTICE`, `SECURITY.md`, GitHub Bug/Feature Issue Templates, and Pull Request template; aligned `LICENSE` with canonical SPDX Apache-2.0 text so GitHub detects `Apache-2.0` cleanly.
- **OpenAPI & E2E Coverage**: Documented all 13 Device Model Hub endpoints in `/api/v1/openapi.json` and added end-to-end smoke verification for profile CRUD, YAML export, clone, NetBox import, device drill-down, and cleanup.

### Changed
- Aligned `WelcomePortalPage` narrative with the dual-engine Workplace Governance + Lightweight DCIM & 89-model catalog positioning.
- Extracted `assessDeviceRisk` into `frontend/src/lib/deviceRisk.ts` and cleared remaining ESLint `react-refresh` warnings (`0 errors, 0 warnings`).

## [1.0.0] - 2026-12-24

### Highlights
- **Dual-Engine Convergence**: Unified sidebar navigation and product architecture around **Workplace Governance（职场治理）** and **Lightweight Server-Room DCIM（机房 DCIM）**, keeping telemetry strictly opt-in (`ENABLE_TELEMETRY=false` by default).
- **Device Model Hub（设备型号中心）**: PostgreSQL-backed hardware catalog shipping **89 built-in YAML models across 28 enterprise vendors** with complete power, airflow, weight (`weight_kg`), and installation form-factor (`rack` / `tower` / `floor_cabinet` / `wall_ceiling` / `desktop`) metadata, online CRUD & port designer, NetBox YAML import/export, zero-dependency dynamic SVG faceplates, and U-collision / additive port-sync guards.
- **Clean Empty-DB Cold Start**: Added `POST /api/v1/governance/checklists/import-builtin` for one-click idempotent import of 4 approved starter templates (Network, Power/UPS, Door Access, Structured Cabling) plus an auto-hiding **3-step Quick Start** onboarding card on the governance overview.
- **Open-Source Release Facade**: Added Apache-2.0 `LICENSE`, bilingual `README.md` / `README.en.md`, `CHANGELOG.md`, `CONTRIBUTING.md`, and aligned standalone production Compose (`deploy/docker-compose.prod.yml`).

### Added
- **Workplace Governance**:
  - Multi-city workplace risk scoring, mandatory + reproducible monthly random sampling plans, and shareable expiring read-only audit snapshots.
  - Offline-ready mobile single-step field inspection (`InspectionCardStepper`), watermarked photo evidence, IndexedDB staging, and PWA Service Worker.
  - Vendor- and site-scoped rectification workflow with strict four-eyes verification (`submitter != verifier`), batch verification/reminders (`POST /api/v1/governance/rectifications/batch`), and SLA escalation policies.
  - Monthly governance PDF report (`GET /api/v1/governance/reports/monthly.pdf`) and SHA-256 verified **Compliance Evidence Bundle ZIP** (`GET /api/v1/governance/reports/monthly/evidence-bundle.zip` with `MANIFEST.sha256`).
  - Versioned living Wiki ledger with automatic synchronization on inspection completion, rectification closure, and monthly archiving.
- **Lightweight Server-Room DCIM**:
  - Interactive 2D room floorplan, 42U front/rear rack elevation diagrams, interactive switch faceplate port status, and **Device Model Hub** (`018_device_profile_lifecycle.sql`, `019_profile_form_factor_and_rack_weight.sql`) with **89 built-in YAML models across 28 vendors** (rack switches, routers, firewalls, servers, storage/NAS, UPS/battery packs, PDUs, passive accessories, tower servers/UPS, floor battery cabinets, wall/ceiling APs/cameras/access controllers, and desktop gateways).
  - Online hardware profile lifecycle management: create/clone/edit/archive/reset-default, visual port-group designer, NetBox & SiteWard YAML import/export (`POST /api/v1/catalog/import-netbox`), zero-dependency dynamic SVG faceplates & non-rack form-factor illustrations, fleet-wide U-collision protection (HTTP 409), additive missing-port sync (`POST /api/v1/profiles/{id}/sync-ports`), and RBAC-scoped profile-to-device drill-down (`GET /api/v1/profiles/{id}/devices`).
  - **Rack Capacity Planner & Placement Recommender** (`GET /api/v1/capacity/summary`, `GET /api/v1/capacity/recommend`) tracking U-space, contiguous free blocks, IT power load (excluding UPS/PDU supply equipment from IT load), rack weight load (`max_load_kg`, warning/critical thresholds), and non-rack floor/tower device weight aggregation.
  - **Ledger Device Risk Tab**: Surfaces EOL/near-EOL hardware, single-PSU critical IT devices (excluding supply-side UPS), and non-rack floor/tower assets with direct room/inspector drill-down.
  - **Device Lifecycle Timeline** (`GET /api/v1/devices/{id}/timeline`) aggregating device audits, rectifications, incidents, config snapshots, and events.
  - Power routing map with pseudo-redundant dual-power detection, zero-dependency QR asset labels, batch CSV device import (`POST /api/v1/devices/import-csv`), and formula-safe CSV exports.
  - Consolidated room/rack secondary operations into a clean **"机房工具箱"** dropdown.
- **Security, Enterprise Ops & Developer Experience**:
  - Room-scoped and vendor-scoped RBAC, server-side JWT revocation & admin force-logout, per-account login lockout, CSRF Origin guard, Scoped API Tokens (`016_api_tokens.sql`), and attachment download CSP sandboxing.
  - OIDC/OAuth2 SSO with claim-to-role mapping (`014_sso_role_mapping.sql`), multi-channel webhooks (DingTalk, WeCom, Feishu, generic JSON) with delivery audit & retry, AES-256-GCM encrypted backups (`SWENC1`) with S3 SigV4 off-site archival & restore drill, system diagnostics & safe orphan attachment cleanup, and OpenAPI 3.1 contract (`/api/v1/openapi.json`).
  - Slimmed Settings IA into 4 daily tabs + 1 collapsible **"高级运维与集成"** accordion tab to keep day-to-day workflows focused.
  - Global RBAC-scoped search (`GET /api/v1/search`) wired into the `Cmd/Ctrl+K` Command Palette.
  - Lean production builds (`-tags "nodemo notelemetry"`), `/readyz` readiness probe, structured JSON logging, `/metrics` Prometheus endpoint, and dual-arch (`linux/amd64`, `linux/arm64`) GHCR CI builds.
