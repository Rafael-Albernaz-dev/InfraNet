package equipment

// DeviceEditBase is the editable configuration observed when the form opened.
type DeviceEditBase struct {
	GroupID      string    `json:"group_id"`
	Role         Role      `json:"role"`
	Address      string    `json:"address"`
	Port         int       `json:"port"`
	Transport    Transport `json:"transport"`
	CredentialID string    `json:"credential_id"`
}
