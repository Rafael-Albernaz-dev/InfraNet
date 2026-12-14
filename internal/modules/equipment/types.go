// Package equipment defines the shared domain contract types across inventory, pppoe, radio, and monitoring.
package equipment

import (
	"context"
	"infradesktop/internal/modules/access"
	"time"
)

type Code = access.Code

const (
	OK                           = access.OK
	Invalid                      = access.Invalid
	Changed                      = access.Changed
	Unavailable                  = access.Unavailable
	InvalidDeviceName       Code = "DEVICE_NAME_INVALID"
	InvalidDeviceAddress    Code = "DEVICE_ADDRESS_INVALID"
	InvalidDevicePort       Code = "DEVICE_PORT_INVALID"
	InvalidCredentialAlias  Code = "CREDENTIAL_ALIAS_INVALID"
	InvalidCredentialUser   Code = "CREDENTIAL_USER_INVALID"
	InvalidCredentialSecret Code = "CREDENTIAL_SECRET_INVALID"
	Revision                Code = "REVISION_CONFLICT"
	VaultUnavailable        Code = "VAULT_UNAVAILABLE"
	MissingCredential       Code = "CREDENTIAL_NOT_FOUND"
	Inactive                Code = "DEVICE_INACTIVE"
	TrustRequired           Code = "TRUST_REQUIRED"
	TrustChanged            Code = "TRUST_CHANGED"
	Limit                   Code = "LIMIT_EXCEEDED"
	Cancelled               Code = "CANCELLED"
	Partial                 Code = "PARTIAL"
	MaxDevices                   = 5000
	MaxCredentials               = 128
	PageSize                     = 16
	MaxJobs                      = 32
	MaxConcurrent                = 2
	MaxOperations                = 2048
	QueryBudget                  = 20 * time.Second
	JobRetention                 = 2 * time.Minute
	AbandonedReadRetention       = 5 * time.Second
)

// Safe projections have no secret, key or ciphertext fields.
type Credential struct {
	ID       string `json:"id"`
	Alias    string `json:"alias"`
	User     string `json:"user"`
	Revision uint64 `json:"revision"`
	Links    int    `json:"links"`
}

type InterfaceReading struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Running  bool   `json:"running"`
	Disabled bool   `json:"disabled"`
}

// InterfacePart describes a bounded static-interface snapshot separately from summary.
type InterfacePart struct {
	CountsKnown bool   `json:"counts_known"`
	Status      string `json:"status"`
	Code        Code   `json:"code"`
	At          string `json:"observed_at"`
	Source      string `json:"source"`
	Total       int    `json:"total"`
	Eligible    int    `json:"eligible"`
	Dynamic     int    `json:"dynamic"`
}

type TrustAcceptance struct {
	Mode        string `json:"mode"`
	At          string `json:"accepted_at"`
	UID         uint32 `json:"uid"`
	Company     string `json:"company_id"`
	DeviceID    string `json:"device_id"`
	Address     string `json:"address"`
	Port        int    `json:"port"`
	Revision    uint64 `json:"revision"`
	Fingerprint string `json:"fingerprint"`
	Proof       string `json:"proof,omitempty"`
}

type Attempt struct {
	IdentityObservation string `json:"identity_observation,omitempty"`
	IdentityMismatch    string `json:"identity_mismatch,omitempty"`
	DeviceRevision      uint64 `json:"device_revision,omitempty"`
	CredentialRevision  uint64 `json:"credential_revision,omitempty"`
	AuthPolicy          uint64 `json:"auth_policy,omitempty"`
	JobID               string `json:"job_id"`
	State               string `json:"state"`
	Code                Code   `json:"code"`
	At                  string `json:"at"`
}
type Observation struct {
	UptimeNS      *int64             `json:"uptime_ns,omitempty"`
	InterfacePart *InterfacePart     `json:"interface_part,omitempty"`
	Identity      string             `json:"identity"`
	Version       string             `json:"version"`
	Family        string             `json:"family"`
	Board         string             `json:"board"`
	Uptime        string             `json:"uptime"`
	CPU           int                `json:"cpu_percent"`
	FreeMemory    uint64             `json:"free_memory_bytes"`
	TotalMemory   uint64             `json:"total_memory_bytes"`
	Interfaces    []InterfaceReading `json:"interfaces"`
	At            string             `json:"observed_at"`
	Source        string             `json:"source"`
	Quality       string             `json:"quality"`
}

type PulseStatus struct {
	LatencyMS   *float64 `json:"latency_ms,omitempty"`
	LossPercent *float64 `json:"loss_percent,omitempty"`
	State       string   `json:"state"`
	Since       string   `json:"since"`
	LastReply   string   `json:"last_reply"`
	CheckedAt   string   `json:"checked_at"`
}

type LiveReading struct {
	FaultAt       string `json:"fault_at,omitempty"`
	CPU           *int   `json:"cpu,omitempty"`
	Clients       *int   `json:"clients,omitempty"`
	UptimeSeconds *int64 `json:"uptime_seconds,omitempty"`
	At            string `json:"at,omitempty"`
	Fault         string `json:"fault"`
}
type ConfigSummary struct {
	At        string `json:"at"`
	Unchanged bool   `json:"unchanged"`
}

const (
	DeviceStateNoAccess     = "SEM ACESSO"
	DeviceStateSearching    = "PROCURANDO"
	CPEIdentityMismatchKey  = "key"
	CPEIdentityMismatchMAC  = "mac"
	CPEIdentityMismatchLink = "link"
)

type AccessFailure struct {
	Code             Code   `json:"code"`
	At               string `json:"at,omitempty"`
	IdentityMismatch string `json:"identity_mismatch,omitempty"`
}

type Maintenance struct {
	Until  string `json:"until"`
	Reason string `json:"reason,omitempty"`
}

type Device struct {
	AccessFailure   *AccessFailure   `json:"access_failure,omitempty"`
	Config          *ConfigSummary   `json:"config,omitempty"`
	CPELogin        *CPELogin        `json:"cpe_login,omitempty"`
	Note            string           `json:"note,omitempty"`
	Maintenance     *Maintenance     `json:"maintenance,omitempty"`
	TrashedAt       string           `json:"trashed_at,omitempty"`
	LastReboot      string           `json:"last_reboot,omitempty"`
	GroupPath       string           `json:"group_path"`
	ModelLabel      string           `json:"model_label,omitempty"`
	Identity        string           `json:"identity"`
	GroupID         string           `json:"group_id"`
	Live            *LiveReading     `json:"live,omitempty"`
	Pulse           *PulseStatus     `json:"pulse,omitempty"`
	RadioSummary    *RadioSummary    `json:"radio_summary,omitempty"`
	Monitoring      *DeviceHealth    `json:"monitoring,omitempty"`
	MonitoringAt    string           `json:"monitoring_at,omitempty"`
	Role            Role             `json:"role"`
	PPPoE           *PPSummary       `json:"pppoe,omitempty"`
	TrustAcceptance *TrustAcceptance `json:"trust_acceptance,omitempty"`
	LastAttempt     *Attempt         `json:"last_attempt,omitempty"`
	ID              string           `json:"id"`
	Name            string           `json:"name"`
	Block           string           `json:"block"`
	Address         string           `json:"address"`
	Port            int              `json:"port"`
	Transport       Transport        `json:"transport"`
	CredentialID    string           `json:"credential_id"`
	Revision        uint64           `json:"revision"`
	Active          bool             `json:"active"`
	Fingerprint     string           `json:"fingerprint"`
	TrustOrigin     string           `json:"trust_origin"`
	Result          *Observation     `json:"result,omitempty"`
}

type SealedCredential struct {
	Metadata Credential
	Envelope []byte
}

type State struct {
	CompanyPulsePolicy    PulsePolicyRecord
	DevicePulsePolicies   map[string]PulsePolicyRecord
	GroupPulsePolicies    map[string]PulsePolicyRecord
	Groups                []Group
	CredentialDefaults    map[string]string
	Installation, Company string
	WrappedKey            []byte
	Credentials           []SealedCredential
	Devices               []Device
	Operations            []Operation
	PendingEvents         []EventRow `json:"-"`
}

// CollectionActive reports whether background and on-demand collection may run for d.
func CollectionActive(d Device) bool {
	return d.Active && d.TrashedAt == ""
}

// InMaintenance reports whether d has an active maintenance window at now.
func InMaintenance(d Device, now time.Time) bool {
	if d.Maintenance == nil || d.Maintenance.Until == "" {
		return false
	}
	until, err := time.Parse(time.RFC3339Nano, d.Maintenance.Until)
	if err != nil {
		return false
	}
	return now.Before(until)
}

type ChainDownstreamStore interface {
	DownstreamDeviceIDs(context.Context, string, string) ([]string, Code)
}

type Store interface {
	ReadEquipment(context.Context, string) (State, Code)
	UpdateEquipment(context.Context, string, func(*State) Code) Code
}

type Authorizer interface {
	WithAuthorization(context.Context, uint32, access.Command, func(uint64) Code) Code
}

type Vault interface {
	Available() bool
	Ready(string, string, []byte) bool
	Seal(installation, company, id string, revision uint64, secret string, wrapped []byte) ([]byte, []byte, Code)
	Open(installation, company, id string, revision uint64, envelope, wrapped []byte) (string, Code)
	Stamp(string) (string, Code)
}

type Remote interface {
	Inspect(context.Context, Device) (string, Code)
	Query(context.Context, Device, string, string, func() Code) (*Observation, Code)
}
type IDs interface{ ID() (string, Code) }

type CPEBindStage string

const (
	CPEBindAP   CPEBindStage = "ap_registration"
	CPEBindRead CPEBindStage = "cpe_read"
	CPEBindWLAN CPEBindStage = "wlan_check"
	CPEBindSave CPEBindStage = "save_link"
)

type Job struct {
	CPEBindStage CPEBindStage  `json:"cpe_bind_stage,omitempty"`
	Failure      *RadioFailure `json:"failure,omitempty"`
	PPPoE        *PPAttempt    `json:"pppoe,omitempty"`
	ID           string        `json:"id"`
	DeviceID     string        `json:"device_id"`
	Kind         string        `json:"kind"`
	State        string        `json:"state"`
	Code         Code          `json:"code"`
	Fingerprint  string        `json:"fingerprint,omitempty"`
	Result       *Observation  `json:"result,omitempty"`
}

type View struct {
	PulsePolicies        *PulsePolicyCatalog `json:"pulse_policies,omitempty"`
	PulsePolicy          *PulsePolicyView    `json:"pulse_policy,omitempty"`
	ContactCode          Code                `json:"contact_code,omitempty"`
	Groups               []Group             `json:"groups,omitempty"`
	TablePreference      *TablePreference    `json:"table_preference,omitempty"`
	PulseNetwork         string              `json:"pulse_network,omitempty"`
	PulseNetworkSince    string              `json:"pulse_network_since,omitempty"`
	PulseReason          string              `json:"pulse_reason,omitempty"`
	PulseReasonInterface string              `json:"pulse_reason_interface,omitempty"`
	PulseOnline          int                 `json:"pulse_online,omitempty"`
	ImportItems          []ImportItem        `json:"import_items,omitempty"`
	ImportReceipt        *ImportReceipt      `json:"import_receipt,omitempty"`
	BulkReceipt          *BulkReceipt        `json:"bulk_receipt,omitempty"`
	Blocks               []string            `json:"blocks,omitempty"`
	Models               []string            `json:"models,omitempty"`
	CredentialDefaults   map[string]string   `json:"credential_defaults,omitempty"`
	Total                int                 `json:"total_devices"`
	TrashedCount         int                 `json:"trashed_count,omitempty"`
	OperationState       string              `json:"operation_state,omitempty"`
	Devices              []Device            `json:"devices"`
	Credentials          []Credential        `json:"credentials"`
	Device               *Device             `json:"device,omitempty"`
	Credential           *Credential         `json:"credential,omitempty"`
	Job                  *Job                `json:"job,omitempty"`
	Next                 int                 `json:"next_cursor"`
	VaultAvailable       bool                `json:"vault_available"`
}
