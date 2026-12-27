package domain

type PeerHealthPayload struct {
	NodeID       string `json:"node_id"`
	Role         string `json:"role"`
	Term         int64  `json:"term"`
	ServerTimeMs int64  `json:"server_time_ms"`
	PgOK         bool   `json:"pg_ok"`
	VmOK         bool   `json:"vm_ok"`
	NatsOK       bool   `json:"nats_ok"`
}

type CollectorStats struct {
	Enabled         bool   `json:"enabled"`
	IntervalSec     int    `json:"interval_sec"`
	WorkerCount     int    `json:"worker_count"`
	TrapAddr        string `json:"trap_addr"`
	CyclesTotal     int64  `json:"cycles_total"`
	SamplesWritten  int64  `json:"samples_written"`
	TrapsReceived   int64  `json:"traps_received"`
	LastCycleMs     int64  `json:"last_cycle_ms"`
	CooldownDevices int    `json:"cooldown_devices"`
	LastCycleAt     string `json:"last_cycle_at,omitempty"`
}

type SchedulerStats struct {
	RectScansTotal        int64 `json:"rect_scans_total"`
	RectEscalatedTotal    int64 `json:"rect_escalated_total"`
	ConfigBackupsTotal    int64 `json:"config_backups_total"`
	ConfigChangesDetected int64 `json:"config_changes_detected"`
	MaintenanceRunsTotal  int64 `json:"maintenance_runs_total"`
}
