package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"dcim/internal/domain"
	"dcim/internal/store"
)

func (s *Server) registerGrafanaGovernanceRoutes(
	anyAuth, govWrite, reviewAuth, adminAuth func(http.HandlerFunc) http.HandlerFunc,
) {
	// Analytics (trends, timeline annotations, sparklines, escalation summary)
	s.mux.HandleFunc("GET /api/v1/governance/analytics", anyAuth(s.handleGovernanceAnalytics))

	// Silence-aware Escalation Policy & Live Evaluation
	s.mux.HandleFunc("GET /api/v1/governance/escalation-policy", anyAuth(s.handleGetEscalationPolicy))
	s.mux.HandleFunc("PUT /api/v1/governance/escalation-policy", reviewAuth(s.handleSaveEscalationPolicy))
	s.mux.HandleFunc("GET /api/v1/governance/escalations", anyAuth(s.handleListEscalations))

	// Read-only Frozen Snapshots (Grafana Snapshot sharing)
	s.mux.HandleFunc("GET /api/v1/governance/snapshots", anyAuth(s.handleListGovernanceSnapshots))
	s.mux.HandleFunc("POST /api/v1/governance/snapshots", govWrite(s.handleCreateGovernanceSnapshot))
	s.mux.HandleFunc("DELETE /api/v1/governance/snapshots/{id}", reviewAuth(s.handleDeleteGovernanceSnapshot))
	s.mux.HandleFunc("GET /api/v1/public/snapshots/{token}", s.handleGetPublicSnapshot)

	// Provisioning as Code (Declarative Governance Packs)
	s.mux.HandleFunc("GET /api/v1/governance/provisioning/export", anyAuth(s.handleExportProvisioning))
	s.mux.HandleFunc("GET /api/v1/governance/provisioning/presets", anyAuth(s.handleListProvisioningPresets))
	s.mux.HandleFunc("POST /api/v1/governance/provisioning/import", adminAuth(s.handleImportProvisioning))
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func (s *Server) handleGovernanceAnalytics(w http.ResponseWriter, r *http.Request) {
	days := 30
	if raw := r.URL.Query().Get("days"); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && (v == 7 || v == 30 || v == 90 || v == 180) {
			days = v
		}
	}
	city := strings.TrimSpace(r.URL.Query().Get("city"))
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	data, err := s.pg.GetGovernanceAnalytics(r.Context(), s.telemetryEnabled, scope, city, days)
	if err != nil {
		writeInternalError(w, "governance_grafana", err)
		return
	}
	writeJSON(w, 200, data)
}

func (s *Server) handleGetEscalationPolicy(w http.ResponseWriter, r *http.Request) {
	p, err := s.pg.GetEscalationPolicy(r.Context())
	if err != nil {
		writeInternalError(w, "governance_grafana", err)
		return
	}
	writeJSON(w, 200, p)
}

func (s *Server) handleSaveEscalationPolicy(w http.ResponseWriter, r *http.Request) {
	var body domain.GovernanceEscalationPolicy
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, 400, "invalid json: "+err.Error())
		return
	}
	c := ClaimsFromContext(r.Context())
	if c != nil {
		body.UpdatedBy = c.Username
	}
	if err := s.pg.SaveEscalationPolicy(r.Context(), &body); err != nil {
		writeInternalError(w, "governance_grafana", err)
		return
	}
	saved, _ := s.pg.GetEscalationPolicy(r.Context())
	writeJSON(w, 200, saved)
}

func (s *Server) handleListEscalations(w http.ResponseWriter, r *http.Request) {
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	items, summary, err := s.pg.EvaluateRectificationEscalations(r.Context(), scope)
	if err != nil {
		writeInternalError(w, "governance_grafana", err)
		return
	}
	writeJSON(w, 200, map[string]any{
		"summary": summary,
		"items":   items,
	})
}

func (s *Server) handleListGovernanceSnapshots(w http.ResponseWriter, r *http.Request) {
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	items, err := s.pg.ListGovernanceSnapshots(r.Context(), 30, scope)
	if err != nil {
		writeInternalError(w, "governance_grafana", err)
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) handleCreateGovernanceSnapshot(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Title      string `json:"title"`
		City       string `json:"city"`
		WindowDays int    `json:"window_days"`
		ExpireDays int    `json:"expire_days"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)
	if req.WindowDays != 7 && req.WindowDays != 30 && req.WindowDays != 90 && req.WindowDays != 180 {
		req.WindowDays = 30
	}
	if req.ExpireDays <= 0 || req.ExpireDays > 365 {
		req.ExpireDays = 30
	}

	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	if scope.Restricted && len(scope.Locations) == 0 {
		writeErr(w, http.StatusForbidden, "没有可分享的职场范围")
		return
	}
	req.City = strings.TrimSpace(req.City)
	ov, err := s.governanceOverview.BuildCity(r.Context(), s.telemetryEnabled, scope, req.City)
	if err != nil {
		writeInternalError(w, "governance_grafana", err)
		return
	}
	analytics, err := s.pg.GetGovernanceAnalytics(r.Context(), s.telemetryEnabled, scope, req.City, req.WindowDays)
	if err != nil {
		writeInternalError(w, "governance_grafana", err)
		return
	}

	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil && c.Username != "" {
		actor = c.Username
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		scopeLabel := "全网"
		if req.City != "" && req.City != "all" {
			scopeLabel = req.City
		}
		title = scopeLabel + "治理看板快照 " + time.Now().Format("2006-01-02 15:04")
	}
	exp := time.Now().UTC().AddDate(0, 0, req.ExpireDays)

	snap := &domain.GovernanceSnapshot{
		Title:      title,
		ScopeCity:  req.City,
		WindowDays: req.WindowDays,
		CreatedBy:  actor,
		ExpiresAt:  &exp,
		Payload: domain.JSONMap{
			"overview":  ov,
			"analytics": analytics,
		},
	}
	if err := s.pg.CreateGovernanceSnapshot(r.Context(), snap, scope); err != nil {
		writeInternalError(w, "governance_grafana", err)
		return
	}
	writeJSON(w, 201, snap)
}

func (s *Server) handleGetPublicSnapshot(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.PathValue("token"))
	if token == "" {
		writeErr(w, 400, "missing snapshot token")
		return
	}
	snap, err := s.pg.GetGovernanceSnapshotByToken(r.Context(), token)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeErr(w, 404, "snapshot not found")
			return
		}
		writeInternalError(w, "governance_grafana", err)
		return
	}
	if snap.ExpiresAt != nil && time.Now().UTC().After(*snap.ExpiresAt) {
		writeErr(w, 410, "snapshot expired")
		return
	}
	writeJSON(w, 200, snap)
}

func (s *Server) handleDeleteGovernanceSnapshot(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if id == "" {
		writeErr(w, 400, "missing id")
		return
	}
	scope := s.resolveGovernanceScope(r.Context(), ClaimsFromContext(r.Context()))
	if err := s.pg.DeleteGovernanceSnapshot(r.Context(), id, scope); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeErr(w, http.StatusNotFound, "snapshot not found")
			return
		}
		writeInternalError(w, "governance_grafana", err)
		return
	}
	writeJSON(w, 200, map[string]any{"deleted": true, "id": id})
}

func (s *Server) handleExportProvisioning(w http.ResponseWriter, r *http.Request) {
	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil && c.Username != "" {
		actor = c.Username
	}
	bundle, err := s.pg.ExportProvisioningBundle(r.Context(), actor)
	if err != nil {
		writeInternalError(w, "governance_grafana", err)
		return
	}
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Disposition", `attachment; filename="siteward-governance-pack.json"`)
	}
	writeJSON(w, 200, bundle)
}

func (s *Server) handleListProvisioningPresets(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]any{"items": store.BuiltInProvisioningPacks()})
}

func (s *Server) handleImportProvisioning(w http.ResponseWriter, r *http.Request) {
	// Support either `{preset_id: "..."}`, `{bundle: {...}}`, or direct ProvisioningBundle JSON
	var generic map[string]json.RawMessage
	if err := json.NewDecoder(r.Body).Decode(&generic); err != nil {
		writeErr(w, 400, "invalid json: "+err.Error())
		return
	}

	var bundle *domain.ProvisioningBundle
	if pRaw, ok := generic["preset_id"]; ok {
		var pid string
		_ = json.Unmarshal(pRaw, &pid)
		pid = strings.TrimSpace(pid)
		for _, p := range store.BuiltInProvisioningPacks() {
			if p.PackID == pid {
				cp := p
				bundle = &cp
				break
			}
		}
		if bundle == nil {
			writeErr(w, 404, "unknown preset_id: "+pid)
			return
		}
	} else if bRaw, ok := generic["bundle"]; ok {
		var b domain.ProvisioningBundle
		if err := json.Unmarshal(bRaw, &b); err != nil {
			writeErr(w, 400, "invalid bundle json: "+err.Error())
			return
		}
		bundle = &b
	} else {
		reBytes, _ := json.Marshal(generic)
		var b domain.ProvisioningBundle
		if err := json.Unmarshal(reBytes, &b); err != nil {
			writeErr(w, 400, "invalid provisioning bundle: "+err.Error())
			return
		}
		bundle = &b
	}

	actor := "admin"
	if c := ClaimsFromContext(r.Context()); c != nil && c.Username != "" {
		actor = c.Username
	}
	count, policyUpdated, err := s.pg.ImportProvisioningBundle(r.Context(), bundle, actor)
	if err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{
		"ok":                  true,
		"pack_name":           bundle.PackName,
		"imported_checklists": count,
		"policy_updated":      policyUpdated,
	})
}
