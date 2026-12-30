# Contributing to SiteWard

Thank you for your interest in contributing to **SiteWard**! Whether you are fixing a bug, improving documentation, adding a YAML device hardware profile, or proposing a new governance/DCIM capability, we welcome your contributions.

## Product Scope & Guiding Principles

SiteWard is focused on two cohesive engines:
1. **Workplace Governance（职场治理）**: Standards, risk scoring, field inspections, four-eyes rectifications, incidents, living Wiki ledgers, and compliance reports.
2. **Lightweight Server-Room DCIM（机房 DCIM）**: 2D rooms, 42U rack elevations, capacity planning, power routing, port wiring, asset QR stickers, and device lifecycle timelines.

To keep the codebase lean and maintainable:
- **Prefer standard libraries**: Avoid introducing heavy third-party dependencies when Go stdlib or lightweight browser/TypeScript primitives suffice.
- **Pure-governance default**: New features must work cleanly with `ENABLE_TELEMETRY=false` and an empty PostgreSQL 16 database (`SEED_DEMO=false`).
- **Keep daily UI clean**: Low-frequency administrative/integration controls belong inside collapsible sections under Settings → **高级运维与集成**, not primary toolbars.

## Development Setup

### Prerequisites
- **Go 1.25+**
- **Node.js 22+** (npm)
- **PostgreSQL 16** (local or via `make up-pg`)

### Running Locally

```sh
# 1. Start PostgreSQL 16
make up-pg

# 2. Start Go backend (http://127.0.0.1:8081)
make dev-all

# 3. Start Vite frontend (http://127.0.0.1:5173)
make dev-frontend
```

## Testing & Verification Checklist

Before opening a Pull Request, please run the relevant checks locally:

### Backend (`backend/`)

Live tests never fall back to application database settings. Use a fresh PostgreSQL 16 database on an isolated instance. Set `TEST_PG_DSN` to the explicit URL of a database ending in `_test`, `TEST_PG_DISPOSABLE=true`, and `TEST_PG_MARKER` to a unique opaque marker of at least 16 characters (not a credential). The provisioner must set the database comment to `siteward:test:<marker>` before running tests; the tests check it on every new connection and never provision it themselves. Do not mark an application database for testing.

For Docker, put `TEST_PG_PASSWORD` and `TEST_PG_MARKER` in an untracked `deploy/.env.test` (restrict permissions; optionally set `TEST_PG_PORT`, default `55432`). Run `make up-test-pg`. Use its `siteward_test` database and export the same marker for `make test-backend`. After verifying the project is `siteward-test`, remove only that disposable stack and its volume with `docker compose --env-file deploy/.env.test -f deploy/docker-compose.test.yml down --volumes`; use a new marker and volume for the next run. Do not reuse the app's configuration or volumes.

With no `TEST_PG_DSN`, live tests skip unless `REQUIRE_LIVE_PG=true`. Set that flag for live verification; a wrong marker or an unavailable configured target always fails. For a test-free application rehearsal, use a separate database marked for that deployment, not the test database.
```sh
cd backend
go vet ./...
go test -race ./...
# Verify lean pure-governance production binary compiles cleanly
go build -tags "nodemo notelemetry" -o /tmp/siteward-lean ./cmd/server
```

If `golangci-lint` is installed locally, run `golangci-lint run ./...` (CI enforces `.golangci.yml`).

### Frontend (`frontend/`)
```sh
cd frontend
npm run lint
npx tsc --noEmit
npm test
npm run build
```

### End-to-End Smoke Test (Optional, runs automatically in CI)
`scripts/e2e_smoke.mjs` verifies the full empty-DB governance closure, RBAC isolation, backup/restore, capacity planner, evidence bundle ZIP, and headless Chromium flows against a fresh PostgreSQL 16 database.

## Adding Hardware Device Profiles

Device profiles live under `catalog/` as YAML files. Follow existing files in `catalog/` and update `DEVICE_CATALOG.md` if adding a new device family.

## Submitting a Pull Request

1. Fork the repository and create a descriptive branch (`feat/...`, `fix/...`, `docs/...`).
2. Keep commits focused and well-scoped; include unit tests for new backend handlers/store logic or frontend components.
3. Update `backend/internal/api/openapi.go` when adding or changing public REST endpoints.
4. Ensure CI passes (`golangci-lint`, backend & frontend tests, PG16 E2E smoke test, and multi-arch Docker builds).

## Reporting Security Issues

Please **do not** open public GitHub issues for suspected security vulnerabilities (authentication bypass, RBAC scope leaks, SSRF, XSS, or secret exposure). Instead, contact the maintainers privately via GitHub Security Advisories or repository owner contact channels with reproduction steps and impact assessment.

## License

By contributing to SiteWard, you agree that your contributions will be licensed under the [Apache License 2.0](LICENSE).
