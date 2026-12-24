package api

import (
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type securityCheckItem struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Status string `json:"status"` // pass | warn
	Detail string `json:"detail"`
}

type uploadStorageDiagnostics struct {
	UploadDir          string `json:"upload_dir"`
	TotalFiles         int    `json:"total_files"`
	TotalBytes         int64  `json:"total_bytes"`
	ReferencedFiles    int    `json:"referenced_files"`
	OrphanFiles        int    `json:"orphan_files"`
	OrphanBytes        int64  `json:"orphan_bytes"`
	ReclaimableFiles   int    `json:"reclaimable_files"`
	ReclaimableBytes   int64  `json:"reclaimable_bytes"`
	MinAgeHoursDefault int    `json:"min_age_hours_default"`
}

type orphanFileCandidate struct {
	Name    string
	Size    int64
	ModTime time.Time
}

func scanUploadDirectory(uploadDir string, referenced map[string]bool, now time.Time, minAge time.Duration) (uploadStorageDiagnostics, []orphanFileCandidate, error) {
	diag := uploadStorageDiagnostics{
		UploadDir:          uploadDir,
		MinAgeHoursDefault: 24,
	}
	if strings.TrimSpace(uploadDir) == "" {
		return diag, nil, nil
	}
	entries, err := os.ReadDir(uploadDir)
	if err != nil {
		if os.IsNotExist(err) {
			return diag, nil, nil
		}
		return diag, nil, err
	}
	candidates := make([]orphanFileCandidate, 0)
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := entry.Name()
		if name == "" || strings.HasPrefix(name, ".") {
			continue
		}
		info, statErr := entry.Info()
		if statErr != nil || !info.Mode().IsRegular() {
			continue
		}
		size := info.Size()
		diag.TotalFiles++
		diag.TotalBytes += size
		if referenced[name] {
			diag.ReferencedFiles++
			continue
		}
		diag.OrphanFiles++
		diag.OrphanBytes += size
		if minAge <= 0 || now.Sub(info.ModTime()) >= minAge {
			diag.ReclaimableFiles++
			diag.ReclaimableBytes += size
			candidates = append(candidates, orphanFileCandidate{
				Name:    name,
				Size:    size,
				ModTime: info.ModTime(),
			})
		}
	}
	return diag, candidates, nil
}

func (s *Server) registerDiagnosticsRoutes(adminAuth func(http.HandlerFunc) http.HandlerFunc) {
	s.mux.HandleFunc("GET /api/v1/system/diagnostics", adminAuth(s.handleSystemDiagnostics))
	s.mux.HandleFunc("POST /api/v1/system/diagnostics/cleanup-attachments", adminAuth(s.handleCleanupOrphanAttachments))
}

func (s *Server) handleSystemDiagnostics(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dbDiag, err := s.pg.GetDBDiagnostics(ctx)
	if err != nil {
		writeInternalError(w, "diagnostics.db", err)
		return
	}
	refFiles, err := s.pg.ListReferencedAttachmentFiles(ctx)
	if err != nil {
		writeInternalError(w, "diagnostics.attachments", err)
		return
	}
	storageDiag, _, err := scanUploadDirectory(s.uploadDir, refFiles, time.Now(), 24*time.Hour)
	if err != nil {
		writeInternalError(w, "diagnostics.upload_dir", err)
		return
	}

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	uptimeSec := int64(time.Since(s.startedAt).Seconds())
	if uptimeSec < 0 {
		uptimeSec = 0
	}

	envMode := strings.TrimSpace(os.Getenv("ENV"))
	if envMode == "" {
		envMode = "development"
	}
	demoNoAuth := s.auth != nil && s.auth.DemoClaims() != nil
	secretOK := s.auth != nil && s.auth.SecretStrengthOK()
	lockedUsers := 0
	if s.auth != nil {
		lockedUsers = s.auth.ActiveLockoutCount()
	}

	checks := []securityCheckItem{
		{
			Key:    "env_mode",
			Label:  "运行环境模式",
			Status: boolStatus(strings.EqualFold(envMode, "production")),
			Detail: fmt.Sprintf("ENV=%s", envMode),
		},
		{
			Key:    "jwt_secret",
			Label:  "JWT 签名密钥强度",
			Status: boolStatus(secretOK),
			Detail: map[bool]string{true: "强随机密钥（≥32 字节）", false: "建议配置 ≥32 字节独立随机 JWT_SECRET"}[secretOK],
		},
		{
			Key:    "demo_no_auth",
			Label:  "演示免密访问控制",
			Status: boolStatus(!demoNoAuth),
			Detail: map[bool]string{true: "已启用免密演示模式（仅建议只读演示）", false: "已强制账号认证（Cookie/Bearer/API Token）"}[demoNoAuth],
		},
		{
			Key:    "csrf_origin_guard",
			Label:  "跨站写请求 Origin/Sec-Fetch-Site 防护",
			Status: "pass",
			Detail: "已启用 Cookie 写请求同源校验",
		},
		{
			Key:    "account_lockout",
			Label:  "跨 IP 账号防爆破保护",
			Status: "pass",
			Detail: fmt.Sprintf("连续 5 次失败自动锁定，当前锁定账号 %d 个", lockedUsers),
		},
		{
			Key:    "telemetry_surface",
			Label:  "纯治理攻击面收敛",
			Status: "pass",
			Detail: map[bool]string{true: "已按需开启实时遥测模块", false: "默认纯治理极简模式（已关闭遥测/仿真）"}[s.telemetryEnabled],
		},
	}

	backupHealth := s.pg.GetBackupHealth(ctx)

	writeJSON(w, http.StatusOK, map[string]any{
		"generated_at": time.Now().UTC(),
		"runtime": map[string]any{
			"go_version":      runtime.Version(),
			"uptime_seconds":  uptimeSec,
			"goroutines":      runtime.NumGoroutine(),
			"heap_alloc_mb":   math.Round((float64(mem.HeapAlloc)/1024/1024)*100) / 100,
			"sys_mem_mb":      math.Round((float64(mem.Sys)/1024/1024)*100) / 100,
			"env":             envMode,
			"telemetry":       s.telemetryEnabled,
			"simulator":       s.enableSim,
			"locked_accounts": lockedUsers,
		},
		"database":        dbDiag,
		"storage":         storageDiag,
		"backup_health":   backupHealth,
		"security_checks": checks,
	})
}

func boolStatus(ok bool) string {
	if ok {
		return "pass"
	}
	return "warn"
}

func (s *Server) handleCleanupOrphanAttachments(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c := ClaimsFromContext(ctx)
	var body struct {
		DryRun      bool `json:"dry_run"`
		MinAgeHours *int `json:"min_age_hours"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)

	minAgeHours := 24
	if body.MinAgeHours != nil {
		if *body.MinAgeHours < 0 || *body.MinAgeHours > 24*365 {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "min_age_hours 必须在 0 ~ 8760 之间"})
			return
		}
		minAgeHours = *body.MinAgeHours
	}

	refFiles, err := s.pg.ListReferencedAttachmentFiles(ctx)
	if err != nil {
		writeInternalError(w, "diagnostics.cleanup_list", err)
		return
	}
	diag, candidates, err := scanUploadDirectory(s.uploadDir, refFiles, time.Now(), time.Duration(minAgeHours)*time.Hour)
	if err != nil {
		writeInternalError(w, "diagnostics.cleanup_scan", err)
		return
	}

	deletedFiles := make([]string, 0, len(candidates))
	var freedBytes int64
	failedCount := 0
	for _, cand := range candidates {
		safeName := filepath.Base(cand.Name)
		if safeName == "" || safeName == "." || safeName == ".." || safeName != cand.Name {
			continue
		}
		if body.DryRun {
			deletedFiles = append(deletedFiles, safeName)
			freedBytes += cand.Size
			continue
		}
		target := filepath.Join(s.uploadDir, safeName)
		if rmErr := os.Remove(target); rmErr != nil && !os.IsNotExist(rmErr) {
			failedCount++
			continue
		}
		deletedFiles = append(deletedFiles, safeName)
		freedBytes += cand.Size
	}

	if !body.DryRun && len(deletedFiles) > 0 {
		s.pg.RecordAudit(ctx, c.Username, "cleanup_orphan_attachments", "attachment", "", map[string]any{
			"deleted_count": len(deletedFiles),
			"freed_bytes":   freedBytes,
			"min_age_hours": minAgeHours,
		})
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"dry_run":        body.DryRun,
		"min_age_hours":  minAgeHours,
		"scanned_files":  diag.TotalFiles,
		"orphan_files":   diag.OrphanFiles,
		"matched_files":  len(candidates),
		"deleted_count":  len(deletedFiles),
		"failed_count":   failedCount,
		"freed_bytes":    freedBytes,
		"sample_deleted": deletedFiles[:min(len(deletedFiles), 20)],
	})
}
