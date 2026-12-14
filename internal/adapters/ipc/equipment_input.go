package ipc

import (
	"infradesktop/internal/modules/equipment"
)

// EquipmentInput is operation-specific on the wire; presence allowlists below
// reject unrelated fields even when their values are zero.
type EquipmentInput struct {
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

func equipmentCommand(uid uint32, owner string, q Request) equipment.Command {
	e := q.Equipment
	return equipment.Command{
		PulsePolicy: equipment.PulsePolicy{PingSeconds: e.PingSeconds, LossesToOffline: e.LossesToOffline, ReadSeconds: e.ReadSeconds},
		Op:          q.Op, UID: uid, GroupEmpty: e.GroupEmpty, GroupID: e.GroupID, ParentID: e.ParentID, Bulk: e.Bulk, Import: e.Import,
		All: e.All, Table: e.Table, TablePreference: e.TablePreference,
		Scope:    capabilityScope(q, owner),
		EditBase: e.EditBase, ID: e.ID, Operation: e.Operation, Revision: e.Revision, Role: e.Role, Name: e.Name, Block: e.Block,
		Address: e.Address, Port: e.Port, Transport: e.Transport, CredentialID: e.CredentialID,
		Active: e.Active, Inactive: e.Inactive, IncludeInactive: e.IncludeInactive, Trashed: e.Trashed,
		Note: e.Note, MaintenanceUntil: e.MaintenanceUntil, MaintenanceReason: e.MaintenanceReason, Search: e.Search,
		State: e.State, Model: e.Model, BlockEmpty: e.BlockEmpty, Cursor: e.Cursor, Alias: e.Alias,
		User: e.User, Secret: e.Secret, Affected: e.Affected, JobID: e.JobID, Fingerprint: e.Fingerprint,
	}
}
