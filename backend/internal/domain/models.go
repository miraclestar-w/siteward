package domain

import "time"

type JSONMap map[string]any

type Location struct {
	ID           string      `json:"id"`
	ParentID     *string     `json:"parent_id,omitempty"`
	Type         string      `json:"type"` // city | building | floor | room
	Code         string      `json:"code"`
	Name         string      `json:"name"`
	GeoLat       *float64    `json:"geo_lat,omitempty"`
	GeoLng       *float64    `json:"geo_lng,omitempty"`
	FloorplanCfg JSONMap     `json:"floorplan_cfg"`
	Attrs        JSONMap     `json:"attrs"`
	RackCount    int         `json:"rack_count,omitempty"`
	DeviceCount  int         `json:"device_count,omitempty"`
	AlertCount   int         `json:"alert_count,omitempty"`
	AvgTempC     *float64    `json:"avg_temp_c,omitempty"`
	TotalPowerKW *float64    `json:"total_power_kw,omitempty"`
	Children     []*Location `json:"children,omitempty"`
}

type Collector struct {
	ID            string    `json:"id"`
	LocationID    string    `json:"location_id"`
	Code          string    `json:"code"`
	Name          string    `json:"name"`
	Mode          string    `json:"mode"`
	HARole        string    `json:"ha_role"`
	Status        string    `json:"status"`
	Version       string    `json:"version"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	ConfigHash    string    `json:"config_hash"`
	Attrs         JSONMap   `json:"attrs"`
}

type Rack struct {
	ID          string   `json:"id"`
	RoomID      string   `json:"room_id"`
	Code        string   `json:"code"`
	Name        string   `json:"name"`
	UHeight     int      `json:"u_height"`
	WidthMM     int      `json:"width_mm"`
	DepthMM     int      `json:"depth_mm"`
	RatedPowerW int      `json:"rated_power_w"`
	MaxLoadKG   float64  `json:"max_load_kg"`
	PosX        float64  `json:"pos_x"`
	PosY        float64  `json:"pos_y"`
	PosZ        float64  `json:"pos_z"`
	RotationDeg float64  `json:"rotation_deg"`
	Attrs       JSONMap  `json:"attrs"`
	UsedU       int      `json:"used_u,omitempty"`
	EstPowerW   int      `json:"est_power_w,omitempty"`
	EstWeightKG float64  `json:"est_weight_kg,omitempty"`
	DeviceCount int      `json:"device_count,omitempty"`
	Devices     []Device `json:"devices,omitempty"`
}

type PortGroupSpec struct {
	Group        string `yaml:"group" json:"group"`
	Prefix       string `yaml:"prefix" json:"prefix"`
	Start        int    `yaml:"start" json:"start"`
	Count        int    `yaml:"count" json:"count"`
	Rows         int    `yaml:"rows" json:"rows"`
	PortCategory string `yaml:"port_category" json:"port_category"`
	SpeedMbps    int    `yaml:"speed_mbps" json:"speed_mbps"`
}

type DeviceProfile struct {
	ID              string          `yaml:"-" json:"id"`
	Slug            string          `yaml:"slug" json:"slug"`
	Category        string          `yaml:"category" json:"category"`
	Vendor          string          `yaml:"vendor" json:"vendor"`
	Model           string          `yaml:"model" json:"model"`
	USize           float64         `yaml:"u_size" json:"u_size"`
	FormFactor      string          `yaml:"form_factor,omitempty" json:"form_factor"`
	IsFullDepth     bool            `yaml:"is_full_depth" json:"is_full_depth"`
	RatedPowerW     int             `yaml:"rated_power_w" json:"rated_power_w"`
	WeightKG        float64         `yaml:"weight_kg,omitempty" json:"weight_kg"`
	Airflow         string          `yaml:"airflow,omitempty" json:"airflow"`
	PowerInputs     int             `yaml:"power_inputs,omitempty" json:"power_inputs"`
	EOSDate         *string         `yaml:"eos_date,omitempty" json:"eos_date,omitempty"`
	EOLDate         *string         `yaml:"eol_date,omitempty" json:"eol_date,omitempty"`
	Specs           JSONMap         `yaml:"specs" json:"specs"`
	FrontImageURL   string          `yaml:"front_image_url" json:"front_image_url"`
	RearImageURL    string          `yaml:"rear_image_url" json:"rear_image_url"`
	PortLayout      []PortGroupSpec `yaml:"port_layout" json:"port_layout"`
	CollectTemplate JSONMap         `yaml:"collect_template" json:"collect_template"`
	CustomSchema    JSONMap         `yaml:"custom_schema" json:"custom_schema"`
	Source          string          `yaml:"-" json:"source"`
	IsCustomized    bool            `yaml:"-" json:"is_customized"`
	IsArchived      bool            `yaml:"-" json:"is_archived"`
	UpdatedAt       *time.Time      `yaml:"-" json:"updated_at,omitempty"`
	DeviceCount     int             `yaml:"-" json:"device_count"`
	IncidentCount   int             `yaml:"-" json:"incident_count"`
}

type Device struct {
	ID            string          `json:"id"`
	RoomID        string          `json:"room_id"`
	RackID        *string         `json:"rack_id,omitempty"`
	UPosition     *int            `json:"u_position,omitempty"`
	MountFace     string          `json:"mount_face"`
	RoomPosX      float64         `json:"room_pos_x"`
	RoomPosY      float64         `json:"room_pos_y"`
	ProfileID     string          `json:"profile_id"`
	ProfileSlug   string          `json:"profile_slug,omitempty"`
	Category      string          `json:"category,omitempty"`
	Vendor        string          `json:"vendor,omitempty"`
	Model         string          `json:"model,omitempty"`
	USize         float64         `json:"u_size,omitempty"`
	FormFactor    string          `json:"form_factor,omitempty"`
	IsFullDepth   bool            `json:"is_full_depth,omitempty"`
	RatedPowerW   int             `json:"rated_power_w,omitempty"`
	WeightKG      float64         `json:"weight_kg,omitempty"`
	PowerInputs   int             `json:"power_inputs,omitempty"`
	EOSDate       *string         `json:"eos_date,omitempty"`
	EOLDate       *string         `json:"eol_date,omitempty"`
	FrontImageURL string          `json:"front_image_url,omitempty"`
	PortLayout    []PortGroupSpec `json:"port_layout,omitempty"`
	CollectorID   *string         `json:"collector_id,omitempty"`
	Name          string          `json:"name"`
	AssetTag      string          `json:"asset_tag"`
	SerialNumber  string          `json:"serial_number"`
	MgmtIP        string          `json:"mgmt_ip"`
	ProtocolCfg   JSONMap         `json:"protocol_cfg"`
	Status        string          `json:"status"`
	Version       int             `json:"version"`
	Attrs         JSONMap         `json:"attrs"`
	Profile       *DeviceProfile  `json:"profile,omitempty"`
	Interfaces    []Interface     `json:"interfaces,omitempty"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

type Interface struct {
	ID              string   `json:"id"`
	DeviceID        string   `json:"device_id"`
	Name            string   `json:"name"`
	IfIndex         int      `json:"if_index"`
	PortCategory    string   `json:"port_category"`
	SpeedMbps       int      `json:"speed_mbps"`
	AdminStatus     string   `json:"admin_status"`
	OperStatus      string   `json:"oper_status"`
	MacAddress      string   `json:"mac_address"`
	IPAddresses     []string `json:"ip_addresses"`
	VLANInfo        JSONMap  `json:"vlan_info"`
	Description     string   `json:"description"`
	PeerInterfaceID *string  `json:"peer_interface_id,omitempty"`
	PeerLabel       string   `json:"peer_label"`
	PeerDeviceID    *string  `json:"peer_device_id,omitempty"`
	PeerDeviceName  string   `json:"peer_device_name,omitempty"`
	PeerDeviceIP    string   `json:"peer_device_ip,omitempty"`
	PeerDeviceModel string   `json:"peer_device_model,omitempty"`
	PeerPortName    string   `json:"peer_port_name,omitempty"`
	CableType       string   `json:"cable_type"`
	CableColor      string   `json:"cable_color"`
	Attrs           JSONMap  `json:"attrs"`
	InBps           float64  `json:"in_bps,omitempty"`
	OutBps          float64  `json:"out_bps,omitempty"`
	OpticalRxDbm    *float64 `json:"optical_rx_dbm,omitempty"`
}

type Event struct {
	DeliveryAttempt string     `json:"-"`
	ID              int64      `json:"id"`
	OccurredAt      time.Time  `json:"occurred_at"`
	ResolvedAt      *time.Time `json:"resolved_at,omitempty"`
	LocationID      *string    `json:"location_id,omitempty"`
	DeviceID        *string    `json:"device_id,omitempty"`
	DeviceName      string     `json:"device_name,omitempty"`
	InterfaceID     *string    `json:"interface_id,omitempty"`
	IfName          string     `json:"if_name,omitempty"`
	EventType       string     `json:"event_type"`
	Severity        string     `json:"severity"`
	Source          string     `json:"source"`
	Summary         string     `json:"summary"`
	Detail          JSONMap    `json:"detail"`
	AckedBy         *string    `json:"acked_by,omitempty"`
	AckedAt         *time.Time `json:"acked_at,omitempty"`
	DedupKey        string     `json:"dedup_key,omitempty"`
	HitCount        int        `json:"hit_count,omitempty"`
	Suppressed      bool       `json:"suppressed,omitempty"`
}

type ConfigSnapshot struct {
	ID          string    `json:"id"`
	DeviceID    string    `json:"device_id"`
	VersionRef  string    `json:"version_ref"`
	CapturedAt  time.Time `json:"captured_at"`
	Source      string    `json:"source"`
	Checksum    string    `json:"checksum"`
	Content     string    `json:"content"`
	DiffSummary string    `json:"diff_summary"`
}

type User struct {
	ID           string    `json:"id"`
	Username     string    `json:"username"`
	PasswordHash string    `json:"-"`
	DisplayName  string    `json:"display_name"`
	Role         string    `json:"role"`
	VendorID     *string   `json:"vendor_id,omitempty"`
	SiteScopes   []string  `json:"site_scopes,omitempty"`
	NotifyPhone  string    `json:"notify_phone,omitempty"`
	IsActive     bool      `json:"is_active"`
	CreatedAt    time.Time `json:"created_at"`
}

type ClusterNode struct {
	NodeID        string    `json:"node_id"`
	AdvertiseURL  string    `json:"advertise_url"`
	Role          string    `json:"role"`
	Status        string    `json:"status"`
	Version       string    `json:"version"`
	StartedAt     time.Time `json:"started_at"`
	LastHeartbeat time.Time `json:"last_heartbeat"`
	PgOK          bool      `json:"pg_ok"`
	VmOK          bool      `json:"vm_ok"`
	NatsOK        bool      `json:"nats_ok"`
	Goroutines    int       `json:"goroutines"`
	MemAllocMB    float64   `json:"mem_alloc_mb"`
	Attrs         JSONMap   `json:"attrs"`
}

type PeerCheck struct {
	FromNode     string    `json:"from_node"`
	ToNode       string    `json:"to_node"`
	Status       string    `json:"status"`
	RTTMs        float64   `json:"rtt_ms"`
	ClockSkewMs  float64   `json:"clock_skew_ms"`
	FailStreak   int       `json:"fail_streak"`
	ErrorMessage string    `json:"error_message"`
	CheckedAt    time.Time `json:"checked_at"`
}

type ClusterLease struct {
	LeaseKey     string    `json:"lease_key"`
	HolderNodeID string    `json:"holder_node_id"`
	AcquiredAt   time.Time `json:"acquired_at"`
	ExpiresAt    time.Time `json:"expires_at"`
	Term         int64     `json:"term"`
}

type ClusterStatus struct {
	SelfNodeID string         `json:"self_node_id"`
	LeaderNode string         `json:"leader_node"`
	QuorumOK   bool           `json:"quorum_ok"`
	Nodes      []ClusterNode  `json:"nodes"`
	PeerChecks []PeerCheck    `json:"peer_checks"`
	Leases     []ClusterLease `json:"leases"`
}

type TimePoint struct {
	Ts    int64   `json:"ts"`
	Value float64 `json:"value"`
}

type TelemetrySeries struct {
	Name   string      `json:"name"`
	Unit   string      `json:"unit"`
	Points []TimePoint `json:"points"`
}

type DevicePatch struct {
	RackID          *string  `json:"rack_id"`
	Name            *string  `json:"name"`
	AssetTag        *string  `json:"asset_tag"`
	SerialNumber    *string  `json:"serial_number"`
	MgmtIP          *string  `json:"mgmt_ip"`
	UPosition       *int     `json:"u_position"`
	MountFace       *string  `json:"mount_face"`
	RoomPosX        *float64 `json:"room_pos_x"`
	RoomPosY        *float64 `json:"room_pos_y"`
	Status          *string  `json:"status"`
	Attrs           JSONMap  `json:"attrs"`
	ExpectedVersion *int     `json:"version"`
}

type LocationPatch struct {
	Code         *string `json:"code"`
	Name         *string `json:"name"`
	FloorplanCfg JSONMap `json:"floorplan_cfg"`
	Attrs        JSONMap `json:"attrs"`
}

type RackPatch struct {
	Code        *string  `json:"code"`
	Name        *string  `json:"name"`
	UHeight     *int     `json:"u_height"`
	WidthMM     *int     `json:"width_mm"`
	DepthMM     *int     `json:"depth_mm"`
	RatedPowerW *int     `json:"rated_power_w"`
	MaxLoadKG   *float64 `json:"max_load_kg"`
	PosX        *float64 `json:"pos_x"`
	PosY        *float64 `json:"pos_y"`
	PosZ        *float64 `json:"pos_z"`
	RotationDeg *float64 `json:"rotation_deg"`
	Attrs       JSONMap  `json:"attrs"`
}

type AuditLogItem struct {
	ID         int64     `json:"id"`
	OccurredAt time.Time `json:"occurred_at"`
	Actor      string    `json:"actor"`
	Action     string    `json:"action"`
	EntityType string    `json:"entity_type"`
	EntityID   string    `json:"entity_id"`
	Diff       JSONMap   `json:"diff"`
}

type InterfacePatch struct {
	Description *string `json:"description"`
	PeerLabel   *string `json:"peer_label"`
	AdminStatus *string `json:"admin_status"`
	Attrs       JSONMap `json:"attrs"`
}

type DashboardCounts struct {
	CityCount       int
	RoomCount       int
	RackCount       int
	TotalDevices    int
	OnlineDevices   int
	TotalInterfaces int
	ActiveAlerts    int
	CriticalAlerts  int
	CollectorOnline int
	CollectorTotal  int
	UsedU           int
	TotalU          int
	RatedPowerW     int
}

type DashboardSummary struct {
	CityCount         int               `json:"city_count"`
	RoomCount         int               `json:"room_count"`
	RackCount         int               `json:"rack_count"`
	TotalDevices      int               `json:"total_devices"`
	OnlineDevices     int               `json:"online_devices"`
	TotalInterfaces   int               `json:"total_interfaces"`
	ActiveAlerts      int               `json:"active_alerts"`
	CriticalAlerts    int               `json:"critical_alerts"`
	WaterLeakAlerts   int               `json:"water_leak_alerts"`
	TotalThroughputGb float64           `json:"total_throughput_gbps"`
	TotalPowerKW      float64           `json:"total_power_kw"`
	RatedPowerKW      float64           `json:"rated_power_kw"`
	AvgUPSLoadPct     float64           `json:"avg_ups_load_pct"`
	AvgUPSBatteryPct  float64           `json:"avg_ups_battery_pct"`
	AvgTempC          float64           `json:"avg_temp_c"`
	AvgHumiPct        float64           `json:"avg_humi_pct"`
	UsedU             int               `json:"used_u"`
	TotalU            int               `json:"total_u"`
	CollectorOnline   int               `json:"collector_online"`
	CollectorTotal    int               `json:"collector_total"`
	ClusterHealthy    int               `json:"cluster_healthy"`
	ClusterTotal      int               `json:"cluster_total"`
	ServedByNode      string            `json:"served_by_node"`
	Rooms             []*Location       `json:"rooms"`
	RecentEvents      []Event           `json:"recent_events"`
	TrafficSeries     []TelemetrySeries `json:"traffic_series"`
}
