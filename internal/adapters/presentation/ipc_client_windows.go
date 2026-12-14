//go:build windows

package presentation

import (
	"context"
	"infradesktop/internal/modules/cfgbackup"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
)

type ipcBranding struct {
	Name   string `json:"name"`
	Logo   string `json:"logo"`
	Accent string `json:"accent"`
}

type ipcCompany struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ipcErrorDetail struct {
	Reason string `json:"reason,omitempty"`
	Entity string `json:"entity_id,omitempty"`
}

type ipcEquipmentInput struct {
	PingSeconds       int                        `json:"ping_seconds,omitempty"`
	LossesToOffline   int                        `json:"losses_to_offline,omitempty"`
	ReadSeconds       int                        `json:"read_seconds,omitempty"`
	EditBase          *equipment.DeviceEditBase  `json:"edit_base,omitempty"`
	GroupEmpty        bool                       `json:"group_empty,omitempty"`
	GroupID           string                     `json:"group_id,omitempty"`
	ParentID          string                     `json:"parent_id,omitempty"`
	All               bool                       `json:"all,omitempty"`
	Table             string                     `json:"table,omitempty"`
	TablePreference   *equipment.TablePreference `json:"table_preference,omitempty"`
	State             string                     `json:"state,omitempty"`
	Import            *equipment.ImportInput     `json:"import,omitempty"`
	Bulk              *equipment.BulkUpdate      `json:"bulk,omitempty"`
	ID                string                     `json:"id,omitempty"`
	Operation         string                     `json:"operation_id,omitempty"`
	Revision          uint64                     `json:"revision,omitempty"`
	Role              equipment.Role             `json:"role,omitempty"`
	Name              string                     `json:"name,omitempty"`
	Address           string                     `json:"address,omitempty"`
	Port              int                        `json:"port,omitempty"`
	Transport         equipment.Transport        `json:"transport,omitempty"`
	CredentialID      string                     `json:"credential_id,omitempty"`
	Block             string                     `json:"block,omitempty"`
	Active            bool                       `json:"active,omitempty"`
	Inactive          bool                       `json:"inactive,omitempty"`
	IncludeInactive   bool                       `json:"include_inactive,omitempty"`
	Trashed           bool                       `json:"trashed,omitempty"`
	Note              string                     `json:"note,omitempty"`
	MaintenanceUntil  string                     `json:"maintenance_until,omitempty"`
	MaintenanceReason string                     `json:"maintenance_reason,omitempty"`
	Search            string                     `json:"search,omitempty"`
	Model             string                     `json:"model,omitempty"`
	BlockEmpty        bool                       `json:"block_empty,omitempty"`
	Cursor            int                        `json:"cursor,omitempty"`
	Alias             string                     `json:"alias,omitempty"`
	User              string                     `json:"user,omitempty"`
	Secret            string                     `json:"secret,omitempty"`
	Affected          int                        `json:"affected_links,omitempty"`
	JobID             string                     `json:"job_id,omitempty"`
	Fingerprint       string                     `json:"fingerprint,omitempty"`
}

type ipcRequest struct {
	DeviceLog          *equipment.LogInput    `json:"device_log,omitempty"`
	Events             *equipment.EventsInput `json:"events,omitempty"`
	Config             *cfgbackup.Input       `json:"config,omitempty"`
	Columns            []string               `json:"columns,omitempty"`
	Radio              *equipment.RadioInput  `json:"radio,omitempty"`
	PPPoE              *equipment.PPInput     `json:"pppoe,omitempty"`
	Equipment          *ipcEquipmentInput     `json:"equipment,omitempty"`
	Op                 string                 `json:"op"`
	Name               string                 `json:"name,omitempty"`
	Password           string                 `json:"password,omitempty"`
	CurrentPassword    string                 `json:"current_password,omitempty"`
	ResetNonce         string                 `json:"reset_nonce,omitempty"`
	Recovery           string                 `json:"recovery,omitempty"`
	Theme              string                 `json:"theme,omitempty"`
	Replace            bool                   `json:"replace_pending,omitempty"`
	Remember           bool                   `json:"remember,omitempty"`
	ExpectedProfile    string                 `json:"expected_profile,omitempty"`
	ExpectedActivation string                 `json:"expected_activation,omitempty"`
	Brand              *ipcBranding           `json:"brand,omitempty"`
}

type ipcData struct {
	DeviceLog      *equipment.LogView    `json:"device_log,omitempty"`
	Events         *equipment.EventsView `json:"events,omitempty"`
	Config         *cfgbackup.View       `json:"config,omitempty"`
	ConfigExport   *cfgbackup.Exported   `json:"config_export,omitempty"`
	Columns        []string              `json:"columns,omitempty"`
	Radio          *equipment.RadioView  `json:"radio,omitempty"`
	VaultAvailable bool                  `json:"vault_available"`
	PPPoE          *equipment.PPView     `json:"pppoe,omitempty"`
	Equipment      *equipment.View       `json:"equipment,omitempty"`
	ProductVersion string                `json:"product_version,omitempty"`
	Brand          *ipcBranding          `json:"brand,omitempty"`
	Setup          bool                  `json:"setup"`
	Authenticated  bool                  `json:"authenticated"`
	Name           string                `json:"name,omitempty"`
	Theme          string                `json:"theme,omitempty"`
	Recovery       string                `json:"recovery,omitempty"`
	ResetNonce     string                `json:"reset_nonce,omitempty"`
	Companies      []ipcCompany          `json:"companies,omitempty"`
	Instance       string                `json:"instance_id"`
	Activation     string                `json:"activation_id"`
	Profile        string                `json:"profile_id"`
	Heartbeat      int64                 `json:"heartbeat"`
}

type ipcResponse struct {
	ErrorDetail *ipcErrorDetail `json:"error_detail,omitempty"`
	RequestID   string          `json:"request_id"`
	Code        foundation.Code `json:"code"`
	Data        *ipcData        `json:"data,omitempty"`
}

type ipcClient interface {
	Call(ctx context.Context, q ipcRequest) ipcResponse
}

type windowsIPCStub struct{}

func (windowsIPCStub) Call(_ context.Context, _ ipcRequest) ipcResponse {
	return ipcResponse{Code: foundation.Unavailable}
}

// NewWindowsStub constructs the presentation service with an unavailable IPC stub
// for Windows shell compilation until named-pipe IPC lands in L-WINDOWS.
func NewWindowsStub() *App {
	return newApp(windowsIPCStub{})
}
