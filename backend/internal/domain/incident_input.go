package domain

type ExternalIncidentInput struct {
	Source               string `json:"source"`
	LocationCode         string `json:"location_code"`
	LocationID           string `json:"location_id"`
	Title                string `json:"title"`
	Severity             string `json:"severity"`
	Category             string `json:"category"`
	Carrier              string `json:"carrier"`
	DeviceModel          string `json:"device_model"`
	AffectedWorkstations int    `json:"affected_workstations"`
	DowntimeMinutes      int    `json:"downtime_minutes"`
	RootCause            string `json:"root_cause"`
	ActionItems          string `json:"action_items"`
}
