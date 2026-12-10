package atlassync

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"time"
)

const (
	ContractVersion  = "1.0"
	MaxSnapshotItems = 5000
	MaxBodyOpenBytes = 16 * 1024 * 1024
	MaxBodyGzipBytes = 2 * 1024 * 1024
	EventRetention   = 7 * 24 * time.Hour
)

type SessionState string

const (
	SessionOnline  SessionState = "ONLINE"
	SessionOffline SessionState = "OFFLINE"
	SessionBlocked SessionState = "BLOQUEADO"
	SessionUnknown SessionState = "DESCONHECIDO"
)

type Origin string

const (
	OriginMeasured Origin = "MEDIDO"
	OriginInferred Origin = "INFERIDO"
	OriginImported Origin = "IMPORTADO"
	OriginManual   Origin = "MANUAL"
	OriginUnknown  Origin = "DESCONHECIDO"
)

type SignalMedium string

const (
	MediumRadio SignalMedium = "RADIO"
	MediumFiber SignalMedium = "FIBRA"
)

type EquipmentKind string

const (
	KindConcentrator EquipmentKind = "CONCENTRADOR"
	KindAP           EquipmentKind = "AP"
	KindCPE          EquipmentKind = "CPE"
	KindPTP          EquipmentKind = "PTP"
	KindOLT          EquipmentKind = "OLT"
	KindSwitch       EquipmentKind = "SWITCH"
	KindRouter       EquipmentKind = "ROTEADOR"
	KindOther        EquipmentKind = "OUTRO"
	KindUnknown      EquipmentKind = "DESCONHECIDO"
)

type EquipmentState string

const (
	EquipmentOnline  EquipmentState = "ONLINE"
	EquipmentOffline EquipmentState = "OFFLINE"
	EquipmentUnknown EquipmentState = "DESCONHECIDO"
)

type EventKind string

const (
	EventPPPSession    EventKind = "PPP_SESSION"
	EventOffline       EventKind = "OFFLINE"
	EventOnline        EventKind = "ONLINE"
	EventReboot        EventKind = "REBOOT"
	EventWirelessDrop  EventKind = "WIRELESS_DROP"
	EventAPClientsLost EventKind = "AP_CLIENTS_LOST"
	EventFirmware      EventKind = "FIRMWARE"
	EventReplaced      EventKind = "REPLACED"
	EventCollectionGap EventKind = "COLLECTION_GAP"
)

type LiveReadStatus string

const (
	LiveReadDone     LiveReadStatus = "DONE"
	LiveReadFailed   LiveReadStatus = "FAILED"
	LiveReadNotFound LiveReadStatus = "NOT_FOUND"
)

type SyncPayload struct {
	ContractVersion   string             `json:"contract_version"`
	CollectorVersion  string             `json:"collector_version,omitempty"`
	Sequence          uint64             `json:"sequence"`
	SentAt            string             `json:"sent_at"`
	SessionsSnapshot  *SessionsSnapshot  `json:"sessions_snapshot,omitempty"`
	InventorySnapshot *InventorySnapshot `json:"inventory_snapshot,omitempty"`
	SessionChanges    []SessionChange    `json:"session_changes,omitempty"`
	Events            []EventItem        `json:"events,omitempty"`
	LiveReadResults   []LiveReadResult   `json:"live_read_results,omitempty"`
}

type SessionChangeKind string

const (
	SessionChangeUp   SessionChangeKind = "UP"
	SessionChangeDown SessionChangeKind = "DOWN"
)

type SessionChange struct {
	ChangeID       string            `json:"change_id"`
	Login          string            `json:"login"`
	ConcentratorID string            `json:"concentrator_id"`
	Change         SessionChangeKind `json:"change"`
	At             string            `json:"at"`
	Reason         *string           `json:"reason"`
	IPAddress      *string           `json:"ip_address"`
	CallerID       *string           `json:"caller_id"`
	CPEMAC         *string           `json:"cpe_mac"`
	APID           *string           `json:"ap_id"`
	ObservedAt     string            `json:"observed_at"`
}

type SessionsSnapshot struct {
	SnapshotID string    `json:"snapshot_id"`
	ObservedAt string    `json:"observed_at"`
	Part       int       `json:"part"`
	Parts      int       `json:"parts"`
	Items      []Session `json:"items"`
}

type Session struct {
	Login          string       `json:"login"`
	ConcentratorID string       `json:"concentrator_id"`
	IPAddress      *string      `json:"ip_address"`
	CallerID       *string      `json:"caller_id"`
	CPEMAC         *string      `json:"cpe_mac"`
	APID           *string      `json:"ap_id"`
	State          SessionState `json:"state"`
	StateOrigin    Origin       `json:"state_origin"`
	Since          *string      `json:"since"`
	ObservedAt     string       `json:"observed_at"`
	Signal         Signal       `json:"signal"`
}

type Signal struct {
	Medium     SignalMedium `json:"medium"`
	DBM        *float64     `json:"dbm"`
	CPEDBM     *float64     `json:"cpe_dbm"`
	Origin     Origin       `json:"origin"`
	ObservedAt *string      `json:"observed_at"`
}

type InventorySnapshot struct {
	SnapshotID string          `json:"snapshot_id"`
	ObservedAt string          `json:"observed_at"`
	Part       int             `json:"part"`
	Parts      int             `json:"parts"`
	Equipment  []EquipmentItem `json:"equipment"`
	Groups     []GroupItem     `json:"groups"`
	Links      []LinkItem      `json:"links"`
}

type EquipmentItem struct {
	ID                string         `json:"id"`
	Name              string         `json:"name"`
	Kind              EquipmentKind  `json:"kind"`
	Vendor            *string        `json:"vendor"`
	Model             *string        `json:"model"`
	Firmware          *string        `json:"firmware"`
	GroupID           *string        `json:"group_id"`
	ManagementAddress string         `json:"management_address"`
	State             EquipmentState `json:"state"`
	MaintenanceUntil  *string        `json:"maintenance_until"`
	LastReadAt        *string        `json:"last_read_at"`
}

type GroupItem struct {
	ID       string  `json:"id"`
	ParentID *string `json:"parent_id"`
	Name     string  `json:"name"`
}

type LinkItem struct {
	ChildID  string `json:"child_id"`
	ParentID string `json:"parent_id"`
	Origin   Origin `json:"origin"`
}

type EventItem struct {
	EventID   string    `json:"event_id"`
	DeviceID  string    `json:"device_id"`
	Kind      EventKind `json:"kind"`
	Subject   string    `json:"subject"`
	StartedAt string    `json:"started_at"`
	EndedAt   *string   `json:"ended_at"`
	Reason    string    `json:"reason"`
	Before    string    `json:"before"`
	After     string    `json:"after"`
}

type LiveReadResult struct {
	RequestID string         `json:"request_id"`
	Status    LiveReadStatus `json:"status"`
	Session   *Session       `json:"session,omitempty"`
	ErrorCode string         `json:"error_code,omitempty"`
}

type DeviceRecord struct {
	Device        equipment.Device
	RadioRole     equipment.Role
	BaseRole      equipment.Role
	InventoryRole equipment.Role
	PresenceState string
	WirelessMAC   string
	Manufacturer  string
}

type ConcentratorSessionBatch struct {
	ConcentratorID string
	ObservedAt     string
	Rows           []equipment.PPRow
}

type SourceData struct {
	Devices              []DeviceRecord
	Groups               []equipment.Group
	PPPCatalog           []equipment.PPPEntry
	ConcentratorSessions []ConcentratorSessionBatch
	RadioLinks           []equipment.RadioLink
	APReadings           []equipment.RadioReading
	InterfaceAPs         []equipment.InterfaceAPs
	Events               []equipment.EventRow
}

type SourceReader interface {
	ReadAtlasSource(ctx context.Context, company string, since time.Time) (SourceData, equipment.Code)
}

type Hasher func(string) string

type BodySizer func(SyncPayload) (openBytes int, gzipBytes int, err error)

type PreviewSummary struct {
	Sessions              int `json:"sessions"`
	SessionsOnline        int `json:"sessions_online"`
	SessionsOffline       int `json:"sessions_offline"`
	SessionsBlocked       int `json:"sessions_blocked"`
	SessionsWithoutCPEMAC int `json:"sessions_without_cpe_mac"`
	SessionsWithoutSignal int `json:"sessions_without_signal"`
	Equipment             int `json:"equipment"`
	EquipmentUnknownKind  int `json:"equipment_unknown_kind"`
	EquipmentNullVendor   int `json:"equipment_null_vendor"`
	EquipmentNullModel    int `json:"equipment_null_model"`
	EquipmentNullFirmware int `json:"equipment_null_firmware"`
	Groups                int `json:"groups"`
	Links                 int `json:"links"`
	Events                int `json:"events"`
	Parts                 int `json:"parts"`
	OpenBytes             int `json:"open_bytes"`
	GzipBytes             int `json:"gzip_bytes"`
}

type PreviewResult struct {
	Summary  PreviewSummary `json:"summary"`
	Payloads []SyncPayload  `json:"payloads"`
}

func AllowedEventKinds() []EventKind {
	return []EventKind{
		EventPPPSession, EventOffline, EventOnline, EventReboot,
		EventWirelessDrop, EventAPClientsLost, EventFirmware, EventReplaced, EventCollectionGap,
	}
}

func IsAllowedEventKind(kind string) bool {
	switch EventKind(kind) {
	case EventPPPSession, EventOffline, EventOnline, EventReboot,
		EventWirelessDrop, EventAPClientsLost, EventFirmware, EventReplaced, EventCollectionGap:
		return true
	default:
		return false
	}
}

func ForbiddenKeys() []string {
	return []string{"password", "secret", "token", "credential", "private_key", "mac_equipment", "port"}
}

type SyncRequest struct {
	Type      string `json:"type"`
	RequestID string `json:"request_id,omitempty"`
	Login     string `json:"login,omitempty"`
	ExpiresAt string `json:"expires_at,omitempty"`
}

type SyncResponse struct {
	Accepted struct {
		Sessions        int `json:"sessions"`
		SessionChanges  int `json:"session_changes"`
		Equipment       int `json:"equipment"`
		Events          int `json:"events"`
		LiveReadResults int `json:"live_read_results"`
	} `json:"accepted"`
	Duplicate      bool          `json:"duplicate"`
	Stale          bool          `json:"stale"`
	NextCallAfterS int           `json:"next_call_after_s"`
	ServerTime     string        `json:"server_time"`
	Requests       []SyncRequest `json:"requests"`
}

type RecentCall struct {
	At          string `json:"at"`
	Kind        string `json:"kind"`
	Part        int    `json:"part,omitempty"`
	Parts       int    `json:"parts,omitempty"`
	Sessions    int    `json:"sessions,omitempty"`
	Changes     int    `json:"changes,omitempty"`
	ChangeLogin string `json:"change_login,omitempty"`
	ChangeKind  string `json:"change_kind,omitempty"`
	Events      int    `json:"events,omitempty"`
	Equipment   int    `json:"equipment,omitempty"`
	Groups      int    `json:"groups,omitempty"`
	Links       int    `json:"links,omitempty"`
	LiveReads   int    `json:"live_reads,omitempty"`
	StatusCode  int    `json:"status_code"`
	ErrorCode   string `json:"error_code,omitempty"`
	DurationMS  int64  `json:"duration_ms"`
}

type LinkRecord struct {
	CollectorID        string `json:"collector_id"`
	KeyID              string `json:"key_id"`
	AccountName        string `json:"account_name"`
	Endpoint           string `json:"endpoint"`
	SealedPrivateKey   []byte `json:"-"`
	Sequence           uint64 `json:"sequence"`
	State              string `json:"state"`
	LinkedAt           string `json:"linked_at"`
	LinkedBy           string `json:"linked_by"`
	StateSince         string `json:"state_since"`
	NextAttemptAt      string `json:"next_attempt_at"`
	LastCallAt         string `json:"last_call_at"`
	LastStatusCode     int    `json:"last_status_code"`
	LastError          string `json:"last_error"`
	LastInventoryHash  string `json:"last_inventory_hash"`
	LastInventoryAt    string `json:"last_inventory_at"`
	LastInventoryCount int    `json:"last_inventory_count"`
	LastSessionsAt     string `json:"last_sessions_at"`
	LastSessionsCount  int    `json:"last_sessions_count"`
	LastEventsAt       string `json:"last_events_at"`
	LastEventIDs       string `json:"last_event_ids"`
	LiveReadNotFound   uint64 `json:"live_read_not_found"`
}

type LinkStatus struct {
	Linked                 bool         `json:"linked"`
	CollectorID            string       `json:"collector_id,omitempty"`
	KeyID                  string       `json:"key_id,omitempty"`
	AccountName            string       `json:"account_name,omitempty"`
	Endpoint               string       `json:"endpoint,omitempty"`
	LinkedAt               string       `json:"linked_at,omitempty"`
	LinkedBy               string       `json:"linked_by,omitempty"`
	State                  string       `json:"state"`
	StateSince             string       `json:"state_since,omitempty"`
	NextAttemptAt          string       `json:"next_attempt_at,omitempty"`
	LastCallAt             string       `json:"last_call_at,omitempty"`
	LastStatusCode         int          `json:"last_status_code,omitempty"`
	LastError              string       `json:"last_error,omitempty"`
	LastSessionsAt         string       `json:"last_sessions_at,omitempty"`
	LastSessionsCount      int          `json:"last_sessions_count,omitempty"`
	LastInventoryAt        string       `json:"last_inventory_at,omitempty"`
	LastInventoryCount     int          `json:"last_inventory_count,omitempty"`
	RecentSessionChanges1m int          `json:"recent_session_changes_1m,omitempty"`
	PendingSessionsAt      string       `json:"pending_sessions_at,omitempty"`
	PendingEvents          int          `json:"pending_events,omitempty"`
	PendingSessionChanges  int          `json:"pending_session_changes,omitempty"`
	QueueSize              int          `json:"queue_size"`
	Sequence               uint64       `json:"sequence,omitempty"`
	LiveReadNotFound       uint64       `json:"live_read_not_found,omitempty"`
	RecentCalls            []RecentCall `json:"recent_calls,omitempty"`
}
