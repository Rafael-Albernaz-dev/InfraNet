package inventory

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"infradesktop/internal/modules/equipment"
)

const (
	MaxNoteRunes           = 500
	MaxMaintenanceDuration = 30 * 24 * time.Hour
	TrashRetention         = 30 * 24 * time.Hour
)

type Maintenance = equipment.Maintenance

// CollectionActive reports whether collection may run for d (active and not trashed).
func CollectionActive(d Device) bool { return equipment.CollectionActive(d) }

// InMaintenance reports whether d is inside its maintenance window at now.
func InMaintenance(d Device, now time.Time) bool { return equipment.InMaintenance(d, now) }

// SetDeviceNote updates a device's local note (<= 500 runes, trimmed) and bumps revision.
func SetDeviceNote(st *State, id string, revision uint64, note string) Code {
	trimmed := strings.TrimSpace(note)
	if utf8.RuneCountInString(trimmed) > MaxNoteRunes {
		return Invalid
	}
	d := DeviceByID(st, id)
	if d == nil || d.Revision != revision {
		return Revision
	}
	d.Note = trimmed
	d.Revision++
	return OK
}

// StartMaintenance marks a device in maintenance until the given future deadline (<= 30 days).
func StartMaintenance(st *State, id string, revision uint64, until time.Time, reason string, now time.Time) Code {
	if !until.After(now) || until.After(now.Add(MaxMaintenanceDuration)) {
		return Invalid
	}
	trimmed := strings.TrimSpace(reason)
	if utf8.RuneCountInString(trimmed) > MaxNoteRunes {
		return Invalid
	}
	d := DeviceByID(st, id)
	if d == nil || d.Revision != revision {
		return Revision
	}
	d.Maintenance = &Maintenance{Until: PPTime(until), Reason: trimmed}
	d.Revision++
	return OK
}

// EndMaintenance clears a device's maintenance window immediately.
func EndMaintenance(st *State, id string, revision uint64) Code {
	d := DeviceByID(st, id)
	if d == nil || d.Revision != revision {
		return Revision
	}
	d.Maintenance = nil
	d.Revision++
	return OK
}

// TrashDevice moves a device to the trash, stopping all collection while preserving history.
func TrashDevice(st *State, id string, revision uint64, now time.Time) Code {
	d := DeviceByID(st, id)
	if d == nil || d.Revision != revision {
		return Revision
	}
	d.TrashedAt = PPTime(now)
	d.Revision++
	return OK
}

// RestoreDevice brings a trashed device back to the active inventory.
func RestoreDevice(st *State, id string, revision uint64) Code {
	d := DeviceByID(st, id)
	if d == nil || d.Revision != revision {
		return Revision
	}
	d.TrashedAt = ""
	d.Revision++
	return OK
}

// PurgeTrash removes devices whose trashed_at is at least 30 days old, returning their IDs.
func PurgeTrash(st *State, now time.Time) []string {
	var purged []string
	kept := st.Devices[:0]
	for _, d := range st.Devices {
		if isTrashExpired(d, now) {
			purged = append(purged, d.ID)
			continue
		}
		kept = append(kept, d)
	}
	st.Devices = kept
	return purged
}

func isTrashExpired(d Device, now time.Time) bool {
	if d.TrashedAt == "" {
		return false
	}
	trashed, err := time.Parse(time.RFC3339Nano, d.TrashedAt)
	if err != nil {
		return false
	}
	return !now.Before(trashed.Add(TrashRetention))
}

func (s *Service) mutateWorkspaceOp(ctx context.Context, st *State, q Command, v *View) Code {
	now := s.Now()
	switch q.Op {
	case "inventory.set-note":
		return applyWorkspaceMutation(st, q.ID, SetDeviceNote(st, q.ID, q.Revision, q.Note), v)
	case "inventory.maintenance-start":
		return s.applyMaintenanceStart(ctx, st, q, now, v)
	case "inventory.maintenance-end":
		return applyWorkspaceMutation(st, q.ID, EndMaintenance(st, q.ID, q.Revision), v)
	case "inventory.trash":
		return applyWorkspaceMutation(st, q.ID, TrashDevice(st, q.ID, q.Revision, now), v)
	case "inventory.restore":
		return applyWorkspaceMutation(st, q.ID, RestoreDevice(st, q.ID, q.Revision), v)
	default:
		return Invalid
	}
}

func (s *Service) applyMaintenanceStart(ctx context.Context, st *State, q Command, now time.Time, v *View) Code {
	until, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(q.MaintenanceUntil))
	if err != nil {
		return Invalid
	}
	code := StartMaintenance(st, q.ID, q.Revision, until, q.MaintenanceReason, now)
	if code != OK {
		return code
	}
	s.cascadeMaintenanceDownstream(ctx, st, q.Scope.Profile, q.ID, Maintenance{Until: PPTime(until), Reason: q.MaintenanceReason}, now)
	v.Device = DeviceByID(st, q.ID)
	return OK
}

func (s *Service) cascadeMaintenanceDownstream(
	ctx context.Context, st *State, profile, rootID string, window Maintenance, now time.Time,
) {
	chainStore, ok := s.Store.(equipment.ChainDownstreamStore)
	if !ok {
		return
	}
	until, err := time.Parse(time.RFC3339Nano, window.Until)
	if err != nil {
		return
	}
	ids, code := chainStore.DownstreamDeviceIDs(ctx, profile, rootID)
	if code != OK {
		return
	}
	for _, childID := range ids {
		child := DeviceByID(st, childID)
		if child == nil || child.TrashedAt != "" {
			continue
		}
		// ignored: child maintenance mirrors parent window; individual revision mismatch is impossible here.
		_ = StartMaintenance(st, child.ID, child.Revision, until, window.Reason, now)
	}
}

func applyWorkspaceMutation(st *State, id string, code Code, v *View) Code {
	if code != OK {
		return code
	}
	v.Device = DeviceByID(st, id)
	return OK
}

func countInventoryDevices(devices []Device) (total, trashed int) {
	for _, d := range devices {
		if d.TrashedAt != "" {
			trashed++
		} else {
			total++
		}
	}
	return total, trashed
}
