package routerssh

import (
	"context"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
	"sync"
	"time"
)

const (
	deviceLogCooldown   = 60 * time.Second
	deviceLogReadBudget = 10 * time.Second
)

// DeviceLogTargetStore provides target lookup and persistence for on-demand device log reads.
type DeviceLogTargetStore interface {
	ReadPPTarget(ctx context.Context, company, deviceID string, reveal bool) (equipment.PPTarget, equipment.Code)
	SaveDeviceLog(ctx context.Context, company string, target equipment.PPTarget, dlog equipment.DeviceLog) equipment.Code
}

// DeviceLogReader performs bounded, rate-limited, read-only RouterOS log collection
// on demand (used for CPEs while the Log tab is open).
type DeviceLogReader struct {
	store    DeviceLogTargetStore
	vault    equipment.Vault
	adapter  Adapter
	cooldown time.Duration
	now      func() time.Time
	mu       sync.Mutex
	cursors  map[string]uint64
	lastRead map[string]time.Time
}

func NewDeviceLogReader(store DeviceLogTargetStore, v equipment.Vault, reg *Registry) *DeviceLogReader {
	return &DeviceLogReader{
		store:    store,
		vault:    v,
		adapter:  Adapter{Registry: reg},
		cooldown: deviceLogCooldown,
		now:      time.Now,
		cursors:  map[string]uint64{},
		lastRead: map[string]time.Time{},
	}
}

func (r *DeviceLogReader) SetClock(fn func() time.Time) {
	if r == nil || fn == nil {
		return
	}
	r.mu.Lock()
	r.now = fn
	r.mu.Unlock()
}

func (r *DeviceLogReader) ReadDeviceLog(ctx context.Context, company, deviceID string) equipment.Code {
	if r == nil || r.store == nil || r.vault == nil {
		return equipment.Unavailable
	}
	if company == "" || deviceID == "" {
		return equipment.Invalid
	}
	key := company + ":" + deviceID
	after, limited := r.beginState(key)
	if limited {
		return equipment.OK
	}
	target, code := r.store.ReadPPTarget(ctx, company, deviceID, true)
	if code != equipment.OK {
		return code
	}
	if code = validateDeviceLogTarget(target); code != equipment.OK {
		return code
	}
	if code = r.checkDeviceLogFamily(ctx, company, target.Device); code != equipment.OK {
		return code
	}
	if !r.vault.Ready(target.Installation, target.Company, target.Wrapped) {
		return equipment.Unavailable
	}
	secret, code := r.vault.Open(target.Installation, target.Company, target.Credential.Metadata.ID,
		target.Credential.Metadata.Revision, target.Credential.Envelope, target.Wrapped)
	defer func() { secret = "" }()
	if code != equipment.OK {
		return code
	}
	readCtx, cancel := context.WithTimeout(ctx, deviceLogReadBudget)
	defer cancel()
	parsed, nextCursor, code := r.readWithWrap(readCtx, target.Device, target.Credential.Metadata.User, secret, after)
	secret = ""
	if code != equipment.OK {
		return code
	}
	if code = r.store.SaveDeviceLog(ctx, company, target, parsed); code != equipment.OK {
		return code
	}
	r.recordRead(key, nextCursor)
	return equipment.OK
}

func (r *DeviceLogReader) checkDeviceLogFamily(ctx context.Context, company string, device equipment.Device) equipment.Code {
	if device.Role != equipment.RoleCPE {
		return equipment.OK
	}
	store, ok := r.store.(interface {
		RadioCurrent(context.Context, string, string) (*equipment.RadioReading, *equipment.RadioProfile, equipment.Code)
	})
	if !ok {
		return equipment.OK
	}
	// ignored: only the radio reading and its compatibility matter for log support.
	reading, _, code := store.RadioCurrent(ctx, company, device.ID)
	if code != equipment.OK {
		return code
	}
	if reading != nil && reading.Compatible &&
		(reading.Family == equipment.RadioAirOSV6 || reading.Family == equipment.RadioIntelbrasWOM) {
		return equipment.RadioCodeUnsupported
	}
	return equipment.OK
}

func validateDeviceLogTarget(target equipment.PPTarget) equipment.Code {
	if !equipment.CollectionActive(target.Device) || target.Device.Transport != equipment.TransportSSH {
		return equipment.Invalid
	}
	if target.Device.Fingerprint == "" {
		return equipment.TrustRequired
	}
	return equipment.OK
}

func (r *DeviceLogReader) beginState(key string) (uint64, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if last, ok := r.lastRead[key]; ok && r.now().Sub(last) < r.cooldown {
		return 0, true
	}
	return r.cursors[key], false
}

func (r *DeviceLogReader) recordRead(key string, cursor uint64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cursors[key] = cursor
	r.lastRead[key] = r.now()
}

func (r *DeviceLogReader) readWithWrap(
	ctx context.Context, d equipment.Device, user, secret string, after uint64,
) (equipment.DeviceLog, uint64, equipment.Code) {
	defer func() { secret = "" }()
	parsed, code := r.adapter.readDeviceLogOnce(ctx, d, user, secret, after)
	if code != equipment.OK {
		secret = ""
		return equipment.DeviceLog{}, after, code
	}
	cursor := after
	if after > 0 && parsed.MaxID < after {
		cursor = 0
		if parsed.MaxID > 0 {
			retry, retryCode := r.adapter.readDeviceLogOnce(ctx, d, user, secret, 0)
			secret = ""
			if retryCode != equipment.OK {
				return equipment.DeviceLog{}, 0, retryCode
			}
			parsed = retry
		}
	}
	secret = ""
	if parsed.MaxID > cursor {
		cursor = parsed.MaxID
	}
	return parsed, cursor, equipment.OK
}

func (a Adapter) readDeviceLogOnce(
	ctx context.Context, d equipment.Device, user, secret string, after uint64,
) (equipment.DeviceLog, equipment.Code) {
	defer func() { secret = "" }()
	okCheck := func() equipment.Code { return equipment.OK }
	connection, code := a.openPPConnection(ctx, d, user, secret, okCheck, deviceLogReadBudget)
	secret = ""
	if code != equipment.OK {
		return equipment.DeviceLog{}, code
	}
	defer connection.close()
	connection.tighten(liveLogWireLimit)
	text, code := connection.run(deviceparse.DeviceLogCommand(after))
	if code != equipment.OK {
		return equipment.DeviceLog{}, code
	}
	return deviceparse.ParseLiveLog(text)
}
