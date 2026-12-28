package api

import (
	"net/http"
	"strings"
)

// buildOpenAPISpec returns a machine-readable OpenAPI 3.1.0 document covering SiteWard's
// core governance, asset, inspection, rectification, incident, backup, SSO, and audit APIs.
func (s *Server) buildOpenAPISpec() map[string]any {
	spec := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "SiteWard DCIM & Multi-Site Governance API",
			"version":     "1.1.0",
			"description": "Lightweight workplace & computer-room governance API: asset/rack ledger, dual-face rack & floorplan layout, multi-hop ODF link tracing, QR field check-in, Device Model Hub, checklist versioning, mobile offline inspection, four-eyes rectification, incident review, monthly PDF reports, read-only snapshots, SSO, encrypted backups, and audit logs.",
		},
		"servers": []map[string]any{
			{"url": "/", "description": "Current SiteWard instance"},
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{
					"type":         "http",
					"scheme":       "bearer",
					"bearerFormat": "JWT or sw_pat_ API Token",
				},
				"apiKeyAuth": map[string]any{
					"type": "apiKey",
					"in":   "header",
					"name": "X-API-Key",
				},
				"cookieAuth": map[string]any{
					"type": "apiKey",
					"in":   "cookie",
					"name": "dcim_token",
				},
			},
		},
		"security": []map[string]any{
			{"bearerAuth": []string{}},
			{"apiKeyAuth": []string{}},
			{"cookieAuth": []string{}},
		},
		"paths": map[string]any{
			"/healthz": map[string]any{
				"get": map[string]any{
					"tags":      []string{"System"},
					"summary":   "Liveness check & node status",
					"security":  []any{},
					"responses": map[string]any{"200": map[string]any{"description": "Alive"}},
				},
			},
			"/readyz": map[string]any{
				"get": map[string]any{
					"tags":      []string{"System"},
					"summary":   "Readiness probe verifying active PostgreSQL connectivity",
					"security":  []any{},
					"responses": map[string]any{"200": map[string]any{"description": "Ready"}, "503": map[string]any{"description": "Database unavailable"}},
				},
			},
			"/api/v1/auth/login": map[string]any{
				"post": map[string]any{
					"tags":      []string{"Auth"},
					"summary":   "Authenticate with username & password",
					"security":  []any{},
					"responses": map[string]any{"200": map[string]any{"description": "Session cookie + user profile"}, "401": map[string]any{"description": "Invalid credentials"}},
				},
			},
			"/api/v1/auth/me": map[string]any{
				"get": map[string]any{
					"tags":      []string{"Auth"},
					"summary":   "Current authenticated user, role, site_scopes, and runtime feature flags",
					"responses": map[string]any{"200": map[string]any{"description": "Current session"}},
				},
			},
			"/api/v1/locations/tree": map[string]any{
				"get": map[string]any{
					"tags":      []string{"Assets"},
					"summary":   "Hierarchical campus / building / room location tree (RBAC site-scoped)",
					"responses": map[string]any{"200": map[string]any{"description": "Location tree"}},
				},
			},
			"/api/v1/views/room/{id}": map[string]any{
				"get": map[string]any{
					"tags":      []string{"Assets"},
					"summary":   "BFF view for a room: racks, mounted devices, cables, power routing",
					"responses": map[string]any{"200": map[string]any{"description": "Room view"}},
				},
			},
			"/api/v1/devices": map[string]any{
				"get":  map[string]any{"tags": []string{"Assets"}, "summary": "List devices (filter by room_id, rack_id, category, q)", "responses": map[string]any{"200": map[string]any{"description": "Device list"}}},
				"post": map[string]any{"tags": []string{"Assets"}, "summary": "Create device asset", "responses": map[string]any{"201": map[string]any{"description": "Created"}}},
			},
			"/api/v1/devices/export.csv": map[string]any{
				"get": map[string]any{"tags": []string{"Assets"}, "summary": "Export RBAC-scoped device inventory as formula-safe UTF-8 CSV", "responses": map[string]any{"200": map[string]any{"description": "CSV download"}}},
			},
			"/api/v1/devices/import-template.csv": map[string]any{
				"get": map[string]any{"tags": []string{"Assets"}, "summary": "Download UTF-8 CSV template for batch device import", "responses": map[string]any{"200": map[string]any{"description": "CSV template"}}},
			},
			"/api/v1/devices/import-csv": map[string]any{
				"post": map[string]any{"tags": []string{"Assets"}, "summary": "Dry-run validate or batch import devices from CSV with RBAC and rack U-slot overlap checks", "responses": map[string]any{"200": map[string]any{"description": "Import summary"}}},
			},
			"/api/v1/governance/rectifications/export.csv": map[string]any{
				"get": map[string]any{"tags": []string{"Governance"}, "summary": "Export RBAC-scoped rectification tickets as formula-safe UTF-8 CSV", "responses": map[string]any{"200": map[string]any{"description": "CSV download"}}},
			},
			"/api/v1/governance/circuits/export.csv": map[string]any{
				"get": map[string]any{"tags": []string{"Governance"}, "summary": "Export RBAC-scoped carrier circuit ledger as formula-safe UTF-8 CSV", "responses": map[string]any{"200": map[string]any{"description": "CSV download"}}},
			},
			"/api/v1/profiles": map[string]any{
				"get":  map[string]any{"tags": []string{"Catalog"}, "summary": "List device catalog profiles (PG source of truth, ETag cached)", "responses": map[string]any{"200": map[string]any{"description": "Profile list"}, "304": map[string]any{"description": "Not modified"}}},
				"post": map[string]any{"tags": []string{"Catalog"}, "summary": "Create custom device model profile (operator/admin)", "responses": map[string]any{"201": map[string]any{"description": "Created profile"}}},
			},
			"/api/v1/profiles/{id}": map[string]any{
				"get":    map[string]any{"tags": []string{"Catalog"}, "summary": "Get device profile detail by ID", "responses": map[string]any{"200": map[string]any{"description": "Profile detail"}}},
				"patch":  map[string]any{"tags": []string{"Catalog"}, "summary": "Update device profile specs, port layout, form factor, or EOS/EOL (with fleet U-collision guard)", "responses": map[string]any{"200": map[string]any{"description": "Updated profile"}, "409": map[string]any{"description": "Fleet rack U-slot conflict"}}},
				"delete": map[string]any{"tags": []string{"Catalog"}, "summary": "Delete unused custom device profile (admin only)", "responses": map[string]any{"200": map[string]any{"description": "Deleted"}, "409": map[string]any{"description": "Profile in use or builtin"}}},
			},
			"/api/v1/profiles/{id}/clone": map[string]any{
				"post": map[string]any{"tags": []string{"Catalog"}, "summary": "Clone an existing profile into a new custom model", "responses": map[string]any{"201": map[string]any{"description": "Cloned profile"}}},
			},
			"/api/v1/profiles/{id}/reset-default": map[string]any{
				"post": map[string]any{"tags": []string{"Catalog"}, "summary": "Restore a customized builtin profile back to its YAML default", "responses": map[string]any{"200": map[string]any{"description": "Restored builtin profile"}}},
			},
			"/api/v1/profiles/{id}/archive": map[string]any{
				"post": map[string]any{"tags": []string{"Catalog"}, "summary": "Archive or unarchive a device profile", "responses": map[string]any{"200": map[string]any{"description": "Updated archive status"}}},
			},
			"/api/v1/profiles/{id}/sync-ports": map[string]any{
				"post": map[string]any{"tags": []string{"Catalog"}, "summary": "Additively synchronize missing port definitions to deployed devices using this profile", "responses": map[string]any{"200": map[string]any{"description": "Sync summary"}}},
			},
			"/api/v1/profiles/{id}/devices": map[string]any{
				"get": map[string]any{"tags": []string{"Catalog"}, "summary": "List RBAC-scoped deployed devices referencing this profile", "responses": map[string]any{"200": map[string]any{"description": "Device usage list"}}},
			},
			"/api/v1/profiles/{id}/export-yaml": map[string]any{
				"get": map[string]any{"tags": []string{"Catalog"}, "summary": "Export a profile as SiteWard YAML", "responses": map[string]any{"200": map[string]any{"description": "YAML file"}}},
			},
			"/api/v1/profiles/import-yaml": map[string]any{
				"post": map[string]any{"tags": []string{"Catalog"}, "summary": "Import SiteWard YAML device profile", "responses": map[string]any{"201": map[string]any{"description": "Imported profile"}}},
			},
			"/api/v1/catalog/import-netbox": map[string]any{
				"post": map[string]any{"tags": []string{"Catalog"}, "summary": "Import NetBox devicetype-library YAML into SiteWard Device Model Hub (admin only)", "responses": map[string]any{"201": map[string]any{"description": "Imported NetBox profile"}}},
			},
			"/api/v1/governance/overview": map[string]any{
				"get": map[string]any{"tags": []string{"Governance"}, "summary": "Executive governance dashboard KPIs, SLA health, and backup freshness", "responses": map[string]any{"200": map[string]any{"description": "Governance overview"}}},
			},
			"/api/v1/governance/checklists": map[string]any{
				"get":  map[string]any{"tags": []string{"Governance"}, "summary": "List checklist templates (filter by category, status)", "responses": map[string]any{"200": map[string]any{"description": "Checklist template list"}}},
				"post": map[string]any{"tags": []string{"Governance"}, "summary": "Create multi-item draft checklist template", "responses": map[string]any{"201": map[string]any{"description": "Created draft template"}}},
			},
			"/api/v1/governance/checklists/{id}": map[string]any{
				"patch":  map[string]any{"tags": []string{"Governance"}, "summary": "Edit draft checklist template metadata and items", "responses": map[string]any{"200": map[string]any{"description": "Updated draft template"}}},
				"delete": map[string]any{"tags": []string{"Governance"}, "summary": "Delete unreferenced draft checklist template", "responses": map[string]any{"200": map[string]any{"description": "Deleted"}}},
			},
			"/api/v1/governance/checklists/{id}/approve": map[string]any{
				"post": map[string]any{"tags": []string{"Governance"}, "summary": "Approve draft checklist template for field inspections", "responses": map[string]any{"200": map[string]any{"description": "Approved"}}},
			},
			"/api/v1/governance/checklists/{id}/clone": map[string]any{
				"post": map[string]any{"tags": []string{"Governance"}, "summary": "Derive v+1 draft (mode=new_version) or copy template (mode=copy)", "responses": map[string]any{"201": map[string]any{"description": "Cloned draft template"}}},
			},
			"/api/v1/governance/checklists/{id}/archive": map[string]any{
				"post": map[string]any{"tags": []string{"Governance"}, "summary": "Archive or restore a checklist template", "responses": map[string]any{"200": map[string]any{"description": "Updated archive status"}}},
			},
			"/api/v1/governance/checklists/import-builtin": map[string]any{
				"post": map[string]any{"tags": []string{"Governance"}, "summary": "Idempotently import the 4 built-in approved starter checklist templates (network, power, access, cabling)", "responses": map[string]any{"200": map[string]any{"description": "Import summary with inserted/skipped counts"}}},
			},
			"/api/v1/governance/inspections": map[string]any{
				"get":  map[string]any{"tags": []string{"Inspections"}, "summary": "List inspection sheets (site-scoped)", "responses": map[string]any{"200": map[string]any{"description": "Inspection list"}}},
				"post": map[string]any{"tags": []string{"Inspections"}, "summary": "Create inspection sheet from checklist template", "responses": map[string]any{"201": map[string]any{"description": "Created"}}},
			},
			"/api/v1/governance/inspections/{id}/complete": map[string]any{
				"parameters": []any{map[string]any{"name": "id", "in": "path", "required": true, "schema": map[string]any{"type": "string", "format": "uuid"}}},
				"post": map[string]any{"tags": []string{"Inspections"}, "summary": "Archive the inspection and open rectifications for failed items",
					"responses": map[string]any{"200": map[string]any{"description": "No applicable items yields a null score, not a passing grade.",
						"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object", "properties": map[string]any{
							"score_pct":           map[string]any{"type": []string{"number", "null"}},
							"score_status":        map[string]any{"enum": []string{"scored", "no_sample"}},
							"applicable_count":    map[string]any{"type": "integer"},
							"auto_rectifications": map[string]any{"type": "integer"},
							"status":              map[string]any{"const": "completed"},
						}}}}}}},
			},
			"/api/v1/governance/inspections/{id}/items/{itemId}": map[string]any{
				"patch": map[string]any{"tags": []string{"Inspections"}, "summary": "Update single inspection checklist item result, notes, and photo evidence", "responses": map[string]any{"200": map[string]any{"description": "Updated"}}},
			},
			"/api/v1/search": map[string]any{
				"get": map[string]any{"tags": []string{"Search"}, "summary": "RBAC-scoped global search across rooms, devices, rectifications, circuits, incidents, and wiki pages", "responses": map[string]any{"200": map[string]any{"description": "Grouped search hits"}}},
			},
			"/api/v1/capacity/summary": map[string]any{
				"get": map[string]any{"tags": []string{"Capacity"}, "summary": "Room and rack U-space, contiguous free blocks, and power capacity utilization summary (RBAC scoped)", "responses": map[string]any{"200": map[string]any{"description": "Capacity summary"}}},
			},
			"/api/v1/capacity/recommend": map[string]any{
				"get": map[string]any{"tags": []string{"Capacity"}, "summary": "Smart rack placement recommendation by U height, power budget, mount face, and depth", "responses": map[string]any{"200": map[string]any{"description": "Ranked placement recommendations"}}},
			},
			"/api/v1/devices/{id}/timeline": map[string]any{
				"get": map[string]any{"tags": []string{"Devices"}, "summary": "Unified device lifecycle timeline (audits, field check-ins, rectifications, incidents, config snapshots, and events)", "responses": map[string]any{"200": map[string]any{"description": "Lifecycle timeline events"}}},
			},
			"/api/v1/devices/{id}/check-in": map[string]any{
				"post": map[string]any{"tags": []string{"Devices"}, "summary": "Record QR-scan or on-site physical inventory check-in for a device", "responses": map[string]any{"201": map[string]any{"description": "Recorded check-in event"}}},
			},
			"/api/v1/racks/{id}/check-in": map[string]any{
				"post": map[string]any{"tags": []string{"Assets"}, "summary": "Record QR-scan or on-site physical inventory check-in for a rack", "responses": map[string]any{"201": map[string]any{"description": "Recorded rack check-in"}}},
			},
			"/api/v1/racks/{id}/check-ins": map[string]any{
				"get": map[string]any{"tags": []string{"Assets"}, "summary": "List recent field check-in history for a rack", "responses": map[string]any{"200": map[string]any{"description": "Rack check-in list"}}},
			},
			"/api/v1/interfaces/{id}/trace": map[string]any{
				"get": map[string]any{"tags": []string{"Assets"}, "summary": "Trace multi-hop end-to-end physical connectivity through passive ODF and patch panels", "responses": map[string]any{"200": map[string]any{"description": "Ordered link trace hops"}}},
			},
			"/api/v1/governance/rectifications": map[string]any{
				"get":  map[string]any{"tags": []string{"Rectifications"}, "summary": "List rectification tickets (site & vendor scoped)", "responses": map[string]any{"200": map[string]any{"description": "Rectification list"}}},
				"post": map[string]any{"tags": []string{"Rectifications"}, "summary": "Create rectification ticket", "responses": map[string]any{"201": map[string]any{"description": "Created"}}},
			},
			"/api/v1/governance/rectifications/batch": map[string]any{
				"post": map[string]any{"tags": []string{"Rectifications"}, "summary": "Batch verify_approve (four-eyes enforced) or batch remind rectifications", "responses": map[string]any{"200": map[string]any{"description": "Per-ticket batch result summary"}}},
			},
			"/api/v1/governance/rectifications/{id}/submit": map[string]any{
				"post": map[string]any{"tags": []string{"Rectifications"}, "summary": "Submit remediation evidence for four-eyes review", "responses": map[string]any{"200": map[string]any{"description": "Submitted"}}},
			},
			"/api/v1/governance/rectifications/{id}/verify": map[string]any{
				"post": map[string]any{"tags": []string{"Rectifications"}, "summary": "Reviewer approves (verified) or rejects rectification", "responses": map[string]any{"200": map[string]any{"description": "Verified or rejected"}}},
			},
			"/api/v1/governance/incidents": map[string]any{
				"get":  map[string]any{"tags": []string{"Incidents"}, "summary": "List incident post-mortems", "responses": map[string]any{"200": map[string]any{"description": "Incident list"}}},
				"post": map[string]any{"tags": []string{"Incidents"}, "summary": "Record incident post-mortem", "responses": map[string]any{"201": map[string]any{"description": "Created"}}},
			},
			"/api/v1/governance/adapters/external-incident": map[string]any{
				"post": map[string]any{"tags": []string{"Integrations"}, "summary": "External alert/ITSM webhook ingest adapter for automatic incident creation", "responses": map[string]any{"201": map[string]any{"description": "Ingested"}}},
			},
			"/api/v1/governance/reports/monthly": map[string]any{
				"get": map[string]any{"tags": []string{"Reports"}, "summary": "Generate monthly governance report; format=pdf returns printable HTML", "responses": map[string]any{"200": map[string]any{"description": "Monthly report"}}},
			},
			"/api/v1/governance/reports/monthly/evidence-bundle.zip": map[string]any{
				"get": map[string]any{"tags": []string{"Reports"}, "summary": "Export compliance audit evidence bundle ZIP (JSON/MD/HTML report + CSV ledgers + SHA-256 manifest)", "responses": map[string]any{"200": map[string]any{"description": "ZIP evidence bundle"}}},
			},
			"/api/v1/governance/snapshots": map[string]any{
				"get":  map[string]any{"tags": []string{"Reports"}, "summary": "List shareable read-only governance snapshots", "responses": map[string]any{"200": map[string]any{"description": "Snapshot list"}}},
				"post": map[string]any{"tags": []string{"Reports"}, "summary": "Create expiring read-only snapshot link", "responses": map[string]any{"201": map[string]any{"description": "Created"}}},
			},
			"/api/v1/system/backup/health": map[string]any{
				"get": map[string]any{"tags": []string{"Backup"}, "summary": "Backup freshness, encryption, off-site S3, and latest restore-drill status", "responses": map[string]any{"200": map[string]any{"description": "Backup health"}}},
			},
			"/api/v1/system/backup/export.zip": map[string]any{
				"get": map[string]any{"tags": []string{"Backup"}, "summary": "Export full governance backup ZIP (optionally AES-256-GCM SWENC1 encrypted)", "responses": map[string]any{"200": map[string]any{"description": "Backup archive"}}},
			},
			"/api/v1/system/backup/verify": map[string]any{
				"post": map[string]any{"tags": []string{"Backup"}, "summary": "Non-destructive restore drill: verifies decryption, SHA-256 integrity, schema version, and table counts", "responses": map[string]any{"200": map[string]any{"description": "Verification result"}}},
			},
			"/api/v1/system/users/{id}/revoke-sessions": map[string]any{
				"post": map[string]any{"tags": []string{"System"}, "summary": "Force-revoke all active JWT sessions and clear login lockout for a user (admin only)", "responses": map[string]any{"200": map[string]any{"description": "Sessions revoked"}}},
			},
			"/api/v1/system/diagnostics": map[string]any{
				"get": map[string]any{"tags": []string{"System"}, "summary": "Runtime health, DB pool/table stats, security baseline checks, and orphan attachment storage diagnostics (admin only)", "responses": map[string]any{"200": map[string]any{"description": "System diagnostics report"}}},
			},
			"/api/v1/system/diagnostics/cleanup-attachments": map[string]any{
				"post": map[string]any{"tags": []string{"System"}, "summary": "Dry-run or safely reclaim unreferenced orphan files from the upload directory (admin only)", "responses": map[string]any{"200": map[string]any{"description": "Cleanup report"}}},
			},
			"/api/v1/system/api-tokens": map[string]any{
				"get":  map[string]any{"tags": []string{"Integrations"}, "summary": "List scoped machine/integration API tokens (admin only)", "responses": map[string]any{"200": map[string]any{"description": "Token list"}}},
				"post": map[string]any{"tags": []string{"Integrations"}, "summary": "Create a new role/site-scoped sw_pat_ API token (secret returned once)", "responses": map[string]any{"201": map[string]any{"description": "Created token + plain secret"}}},
			},
			"/api/v1/system/api-tokens/{id}": map[string]any{
				"delete": map[string]any{"tags": []string{"Integrations"}, "summary": "Revoke an active API token immediately (admin only)", "responses": map[string]any{"200": map[string]any{"description": "Revoked"}}},
			},
			"/api/v1/system/audit-logs": map[string]any{
				"get": map[string]any{"tags": []string{"Audit"}, "summary": "Query audit trail with optional actor, action, q, and limit filters", "responses": map[string]any{"200": map[string]any{"description": "Audit log entries"}}},
			},
			"/api/v1/system/audit-logs/export.csv": map[string]any{
				"get": map[string]any{"tags": []string{"Audit"}, "summary": "Export filtered audit logs as UTF-8 BOM CSV", "responses": map[string]any{"200": map[string]any{"description": "CSV file"}}},
			},
			"/api/v1/system/sso-providers": map[string]any{
				"get": map[string]any{"tags": []string{"SSO"}, "summary": "List configured OIDC / WeCom / Feishu SSO providers & role claim mappings", "responses": map[string]any{"200": map[string]any{"description": "SSO providers"}}},
			},
			"/api/v1/openapi.json": map[string]any{
				"get": map[string]any{"tags": []string{"System"}, "summary": "OpenAPI 3.1.0 specification (ETag cached)", "responses": map[string]any{"200": map[string]any{"description": "OpenAPI JSON"}}},
			},
		},
	}
	for path, raw := range spec["paths"].(map[string]any) {
		item := raw.(map[string]any)
		var parameters []map[string]any
		for _, part := range strings.Split(path, "/") {
			if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
				parameters = append(parameters, map[string]any{"name": strings.Trim(part, "{}"), "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
			}
		}
		if len(parameters) > 0 {
			item["parameters"] = parameters
		}
	}
	return spec
}

func (s *Server) handleOpenAPI(w http.ResponseWriter, r *http.Request) {
	writeETagJSON(w, r, "private, max-age=300", s.buildOpenAPISpec())
}
