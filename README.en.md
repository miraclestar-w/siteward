<p align="center">
  <img src="docs/showcase/siteward-logo.svg" width="96" height="96" alt="SiteWard Logo">
</p>

<h1 align="center">SiteWard</h1>

<p align="center">
  <strong>Multi-Site Workplace Infrastructure Governance & Lightweight Server-Room DCIM</strong>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-Apache_2.0-blue.svg" alt="License: Apache-2.0"></a>
  <a href="https://github.com/miraclestar-w/siteward/actions"><img src="https://github.com/miraclestar-w/siteward/actions/workflows/ci-build.yml/badge.svg" alt="CI Build"></a>
  <img src="https://img.shields.io/badge/Go-1.25+-00ADD8?logo=go&logoColor=white" alt="Go 1.25+">
  <img src="https://img.shields.io/badge/React-19-61DAFB?logo=react&logoColor=black" alt="React 19">
  <img src="https://img.shields.io/badge/PostgreSQL-16-4169E1?logo=postgresql&logoColor=white" alt="PostgreSQL 16">
</p>

<p align="center">
  <a href="README.md">中文文档</a> ·
  <strong>English</strong> ·
  <a href="https://siteward.miracle.us.ci">Live Demo</a> ·
  <a href="#quick-start-5-minutes">Quick Start</a> ·
  <a href="CHANGELOG.md">Changelog</a> ·
  <a href="CONTRIBUTING.md">Contributing</a>
</p>

---

**SiteWard** is a self-hosted open-source platform designed for IT operations teams managing multi-city office sites, branch closets, and compact core server rooms. It unifies two focused operational engines into a single lightweight deployment backed only by **PostgreSQL 16**:

1. **Workplace Governance Engine** — End-to-end closed loop from approved inspection standards and risk-weighted sampling to offline mobile field checklists, vendor-isolated rectification tickets with four-eyes verification, incident post-mortems, living Wiki ledgers, monthly PDF reports, and SHA-256 compliance evidence bundles (`.zip`).
2. **Lightweight DCIM Engine** — Interactive 2D room floorplans, 42U front/rear rack elevation diagrams, **Device Model Hub** with **99 built-in YAML hardware profiles across multiple vendors** (rack, tower, floor cabinet, wall/ceiling, desktop), NetBox YAML import/export, zero-dependency dynamic SVG faceplates, smart rack U-space / IT power / static weight capacity planning & placement, EOL & single-PSU risk visibility, pseudo-redundant power path detection, zero-dependency QR asset stickers, batch CSV import/export, and unified device lifecycle timelines.

> **Language note**: SiteWard's web UI is currently Chinese-first (matching its primary enterprise IT operations audience), while the API contract (`/api/v1/openapi.json`), deployment manifests, and core contributor documentation are cleanly structured for global self-hosting.

<p align="center">
  <img src="docs/showcase/01_governance_overview.png" width="1200" alt="SiteWard Governance Overview">
</p>

## Key Capabilities

- **Governance Closed Loop**: Multi-city risk scoring, monthly mandatory & reproducible random sampling, shareable expiring read-only audit snapshots, four-eyes rectification approval (`submitter != verifier`), batch verification/reminders, and SLA escalation webhooks (DingTalk, WeCom, Feishu, generic JSON).
- **Clean Empty-DB Cold Start & Checklist Versioning**: Production starts completely clean (`SEED_DEMO=false`) with an in-app **3-step Quick Start** guide, one-click idempotent import of 4 starter checklist standards, multi-item drag/reorder/JSON template editor, and full draft → approved → derive-new-version / copy / archive lifecycle.
- **QR Deep-Link Field Check-In & Mobile Inspection (PWA)**: Zero-dependency QR stickers for racks and devices jump straight to the target asset (`?scan=1`) and auto-expand the field check-in bar (recording results into device timelines and compliance audit logs), alongside offline-ready step-by-step mobile inspection cards with watermarked photo evidence and IndexedDB background sync.
- **Device Model Hub & Hardware Catalog**: 99 built-in enterprise hardware profiles across multiple vendors with complete power, airflow, weight (`weight_kg`), and installation form-factor specs; online profile editor & visual port designer, NetBox YAML import/export, dynamic SVG faceplates, U-collision & additive port-sync guards, and profile-to-device drill-down.
- **Dual-Sided Racks, 2D Floorplan & Multi-Hop Link Tracing**: Front / rear / dual-sided 42U rack views (full-depth pass-through vs. half-depth back-to-back placement and one-click face flip), interactive 2D floorplan placement for racks, sensors, and floor-standing/tower equipment, and end-to-end multi-hop cable tracing with automatic passive ODF / patch-panel pass-through and cycle detection.
- **Production Security & Ops**: Server-side JWT revocation & force-logout, per-account login lockout, CSRF Origin guard, room- and vendor-scoped RBAC, Scoped API Tokens, AES-256-GCM encrypted backups (`SWENC1`) with optional S3 SigV4 off-site archival and restore drills, system diagnostics, and optional 64-bit SNMP/SSH telemetry (`ENABLE_TELEMETRY=true`).

## Quick Start (5 Minutes)

Prebuilt `linux/amd64` and `linux/arm64` images are published to GHCR on every commit (`ghcr.io/miraclestar-w/siteward-api`, `ghcr.io/miraclestar-w/siteward-web`).

### Standalone Production (Clean Empty DB)

```sh
git clone https://github.com/miraclestar-w/siteward.git
cd siteward/deploy

cp ../.env.example .env.prod
# Edit .env and set PG_PASSWORD, JWT_SECRET, CLUSTER_PEER_SECRET, ALLOWED_ORIGINS, and BOOTSTRAP_ADMIN_PASSWORD
docker compose --env-file .env.prod -f docker-compose.prod.yml up -d
```

Use separate production and demo projects and environment files. Before upgrading an existing installation, identify the original database and attachment volumes, stop writes, back up both and test restoration in isolation. The new project name creates separate volumes. Restore only verified production data, check users, devices and attachments before switching traffic, and retain the original volumes for rollback.

Open `http://127.0.0.1:8080`, sign in with your bootstrap admin account, and follow the **3-step Quick Start** card on the overview page to create your first room, import the 4 starter checklist templates, and launch your first inspection.

### Local Source Development

Prerequisites: Go 1.25+, Node.js 22+, PostgreSQL 16 (or Docker).

```sh
make up-pg          # Start PostgreSQL 16
make dev-all        # Run Go backend on :8081
make dev-frontend   # Run React + Vite dev server on :5173
```

## Architecture & Tech Stack

- **Backend**: Go 1.25 (`net/http` stdlib router, `pgx/v5`), PostgreSQL 16 (migrations `001`–`019`), zero-external-CGO build tags (`-tags "nodemo notelemetry"` for lean pure-governance binaries), embedded OpenAPI 3.1 spec, stdlib AES-256-GCM / S3 SigV4 / ZIP + SHA-256 evidence bundler.
- **Frontend**: React 19, TypeScript, Vite, Tailwind CSS v4, TanStack Query, ECharts (tree-shaken), IndexedDB offline queue + PWA Service Worker, Vitest (`happy-dom`).
- **Verification**: Full backend `go test -race`, `golangci-lint`, frontend lint/typecheck/unit tests, and headless Chromium E2E smoke test (`scripts/e2e_smoke.mjs`) against a fresh PostgreSQL 16 database.

See [ARCHITECTURE.md](ARCHITECTURE.md), [CHANGELOG.md](CHANGELOG.md), and [CONTRIBUTING.md](CONTRIBUTING.md) for details.

## License

SiteWard is licensed under the [Apache License 2.0](LICENSE). Copyright © 2026 miraclestar-w.

Documentation index: [docs/README.md](docs/README.md).
