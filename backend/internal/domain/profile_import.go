package domain

type ProfileUConflict struct {
	RackID         string `json:"rack_id"`
	RackCode       string `json:"rack_code"`
	DeviceID       string `json:"device_id"`
	DeviceName     string `json:"device_name"`
	UPosition      int    `json:"u_position"`
	ConflictWith   string `json:"conflict_with"`
	Reason         string `json:"reason"`
	RequestedUSize int    `json:"requested_u_size"`
	RackUHeight    int    `json:"rack_u_height"`
}

type ProfileConflictError struct {
	Message   string             `json:"error"`
	Conflicts []ProfileUConflict `json:"conflicts"`
}

func (e *ProfileConflictError) Error() string {
	return e.Message
}
