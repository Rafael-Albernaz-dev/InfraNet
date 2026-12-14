package inventory

import (
	"context"
	"infradesktop/internal/modules/equipment"
	"strings"
	"sync"
	"time"
)

type RunningJob struct {
	PingChanged        chan struct{}
	PingPage           *PPReadResult
	Radio              *RadioView
	RadioInput         RadioInput
	RadioDevices       []Device
	RetainTraffic      bool
	Read               *PPReadResult
	ReadTarget         *PPReadTarget
	PPInput            PPInput
	Ping               *PPPingTarget
	View               Job
	Command            Command
	Device             Device
	CredentialRevision uint64
	Finished           time.Time
	Released           bool
	Cancel             context.CancelFunc
}

type Service struct {
	ContactAttempts map[string]contactAttempt
	ContactSlots    chan struct{}
	Imports         map[string]*importQueue
	Live            LiveReader
	Pulse           PulseReader
	Parser          ImportParser
	Digester        ImportDigester
	Auth            Authorizer
	Store           Store
	Vault           Vault
	Remote          Remote
	IDs             IDs
	Now             func() time.Time
	Mu              sync.Mutex
	Jobs            map[string]*RunningJob
	Closed          bool
	WG              sync.WaitGroup
	Epoch           string
	Origin          time.Time
	// PersistRetry overrides how long a finished result retries its write (tests only).
	PersistRetry PersistRetryLimits
	invalidated  chan struct{}
	jobReleased  chan struct{}
}

// InvalidationSignal returns a channel closed whenever a device, credential,
// or service lifecycle invalidation occurs.
func (s *Service) InvalidationSignal() <-chan struct{} {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.invalidated == nil {
		s.invalidated = make(chan struct{})
	}
	return s.invalidated
}

// NotifyInvalidation wakes every active watcher after an inventory mutation.
func (s *Service) NotifyInvalidation() {
	s.Mu.Lock()
	if s.invalidated != nil {
		close(s.invalidated)
		s.invalidated = make(chan struct{})
	}
	s.Mu.Unlock()
}

// JobReleasedSignal returns a channel closed whenever any running job releases.
func (s *Service) JobReleasedSignal() <-chan struct{} {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	if s.jobReleased == nil {
		s.jobReleased = make(chan struct{})
	}
	return s.jobReleased
}

// NotifyJobReleased wakes callers waiting for an in-flight job to release.
func (s *Service) NotifyJobReleased() {
	s.Mu.Lock()
	if s.jobReleased != nil {
		close(s.jobReleased)
		s.jobReleased = make(chan struct{})
	}
	s.Mu.Unlock()
}

func New(auth Authorizer, store Store, vault Vault, remote Remote, ids IDs, now func() time.Time) *Service {
	epoch, c := ids.ID()
	if c != OK {
		epoch = ""
	}
	return &Service{
		ContactSlots:    make(chan struct{}, 4),
		ContactAttempts: map[string]contactAttempt{},
		Imports:         map[string]*importQueue{},
		Auth:            auth,
		Store:           store,
		Vault:           vault,
		Remote:          remote,
		IDs:             ids,
		Now:             now,
		Jobs:            map[string]*RunningJob{},
		Epoch:           epoch,
		Origin:          time.Now(),
	}
}

func matchingScopeProfile(q Command) bool {
	return q.Scope.Profile != "" &&
		q.Scope.ExpectedProfile == q.Scope.Profile &&
		q.Scope.ExpectedActivation == q.Scope.Activation
}

func (s *Service) Authorized(ctx context.Context, q Command, fn func(uint64) Code) Code {
	if !matchingScopeProfile(q) {
		return Changed
	}
	return s.Auth.WithAuthorization(ctx, q.UID, q.Scope, func(version uint64) Code {
		if q.Authority != 0 && q.Authority != version {
			return Changed
		}
		return fn(version)
	})
}

func (s *Service) Handle(ctx context.Context, q Command) (View, Code) {
	v := View{Devices: []Device{}, Credentials: []Credential{}, VaultAvailable: s.Vault.Available()}
	if pulsePolicyWrite(q.Op) {
		code := s.authorizePulsePolicyWrite(ctx, q, &v)
		return v, code
	}
	c := s.Authorized(ctx, q, func(version uint64) Code {
		q.Authority = version
		code := s.dispatchAuthorized(ctx, q, &v)
		if code == OK && v.Device != nil {
			return s.presentDevice(ctx, q, &v)
		}
		return code
	})
	return v, c
}

func (s *Service) dispatchAuthorized(ctx context.Context, q Command, v *View) Code {
	switch q.Op {
	case "inventory.register":
		return s.startRegistration(ctx, q, v)
	case "inventory.register-status":
		return s.registrationStatus(ctx, q, v)
	case "inventory.register-confirm":
		return s.confirmRegistration(ctx, q, v)
	case "inventory.groups", "inventory.group-create", "inventory.group-rename", "inventory.group-delete":
		return s.handleGroups(ctx, q, v)
	case "inventory.table-preference-get", "inventory.table-preference-set":
		return s.tablePreference(ctx, q, v)
	case "device.query-start", "trust.inspect":
		var c Code
		v.Job, c = s.start(ctx, q)
		return c
	case "device.query-status", "device.query-cancel":
		var c Code
		v.Job, c = s.status(ctx, q)
		return c
	case "trust.confirm":
		return s.confirm(ctx, q, v)
	case "inventory.import-confirm":
		return s.startImportQueue(ctx, q, v)
	case "inventory.import-status", "inventory.import-cancel":
		return s.importQueueStatus(ctx, q, v)
	case "inventory.import-preview":
		return s.handleImport(ctx, q, v)
	case "inventory.bulk-update":
		return s.bulkUpdate(ctx, q, v)
	case "inventory.counters":
		return s.readCounters(ctx, q.Scope.Profile, v)
	case "inventory.list", "inventory.get", "credential.list", "inventory.enroll-status", equipment.ListPulsePoliciesOp:
		return s.handleReadOp(ctx, q, v)
	default:
		return s.mutate(ctx, q, v)
	}
}

func (s *Service) readCounters(ctx context.Context, profile string, v *View) Code {
	store, ok := s.Store.(interface {
		CountTrashedEquipment(context.Context, string) (int, Code)
	})
	if !ok {
		return Unavailable
	}
	count, code := store.CountTrashedEquipment(ctx, profile)
	if code != OK {
		return code
	}
	v.TrashedCount = count
	s.readPulseMetadata(profile, v)
	return OK
}

func (s *Service) handleReadOp(ctx context.Context, q Command, v *View) Code {
	st, c := s.Store.ReadEquipment(ctx, q.Scope.Profile)
	if c != OK {
		return c
	}
	if q.Op == equipment.ListPulsePoliciesOp {
		v.PulsePolicies = projectPulsePolicies(&st)
		v.PulsePolicies.ReadAt = PPTime(s.Now())
		return OK
	}
	projectDeviceNames(&st)
	v.Groups = st.Groups
	v.CredentialDefaults = st.CredentialDefaults
	v.VaultAvailable = s.VaultReady(&st)
	v.Total, v.TrashedCount = countInventoryDevices(st.Devices)
	switch q.Op {
	case "inventory.enroll-status":
		return s.readEnrollStatus(&st, q, v)
	case "inventory.get":
		if q.GroupID != "" {
			return readPulsePolicy(&st, q, v)
		}
		d := DeviceByID(&st, q.ID)
		if d == nil {
			return Invalid
		}
		v.Device = d
		return OK
	case "credential.list":
		return s.listCredentials(&st, q, v)
	default:
		return s.listDevices(&st, q, v)
	}
}

func (s *Service) readEnrollStatus(st *State, q Command, v *View) Code {
	if !ValidID(q.Operation) || !ValidID(q.ID) {
		return Invalid
	}
	v.OperationState = "NOT_FOUND"
	for _, op := range st.Operations {
		if op.ID != q.Operation {
			continue
		}
		if !validEnrollOperation(op, q.ID) {
			return Revision
		}
		v.OperationState = "COMMITTED"
		v.Device = DeviceByID(st, q.ID)
		if v.Device == nil {
			return Unavailable
		}
		break
	}
	if v.OperationState == "NOT_FOUND" {
		s.registrationReceipt(q, v)
	}
	return OK
}

func validEnrollOperation(op Operation, id string) bool {
	if op.Entity != id {
		return false
	}
	return strings.HasPrefix(op.Stamp, `["inventory.enroll" `) ||
		strings.HasPrefix(op.Stamp, `["inventory.create" `)
}

func (s *Service) listCredentials(st *State, q Command, v *View) Code {
	if q.Cursor < 0 || len(q.Search) > 160 || q.Cursor > len(st.Credentials) {
		return Invalid
	}
	end := min(q.Cursor+PageSize, len(st.Credentials))
	for _, c := range st.Credentials[q.Cursor:end] {
		m := c.Metadata
		m.Links = CredentialLinks(st, m.ID)
		v.Credentials = append(v.Credentials, m)
	}
	if end < len(st.Credentials) {
		v.Next = end
	}
	return OK
}

func (s *Service) listDevices(st *State, q Command, v *View) Code {
	if q.Cursor < 0 || len(q.Search) > 160 {
		return Invalid
	}
	if c := validateInventoryFilters(q); c != OK {
		return c
	}
	v.Models = inventoryModels(st.Devices)
	devices := s.withPulse(st.Devices, q.Scope.Profile, v)
	devices = s.withLive(devices, st.Credentials, q.Scope.Profile)
	if q.All {
		all := filterDevices(devices, Command{IncludeInactive: true, Trashed: q.Trashed})
		start := min(q.Cursor, len(all))
		end := min(start+500, len(all))
		v.Devices = all[start:end]
		if end < len(all) {
			v.Next = end
		}
		return OK
	}
	filtered := filterDevices(filterGroupDevices(devices, st.Groups, q), q)
	start := min(q.Cursor, len(filtered))
	end := min(start+PageSize, len(filtered))
	v.Devices = filtered[start:end]
	if end < len(filtered) {
		v.Next = end
	}
	return OK
}

// A live read left by its screen has no result to serve. Keeping it as long as
// the others would fill the job limit while the operator browses clients.
func abandonedLiveRead(j *RunningJob) bool {
	return j.Command.Op == "pppoe.read-start" && j.View.State == "CANCELLED" && !j.RetainTraffic &&
		(j.PPInput.Scope == "live" || j.PPInput.Scope == "traffic")
}

func (s *Service) PruneLocked() {
	for id, j := range s.Jobs {
		retention := JobRetention
		if j.PPInput.Scope == "traffic" {
			retention = TrafficRetention
		}
		if abandonedLiveRead(j) {
			retention = AbandonedReadRetention
		}
		if j.Released && !j.Finished.IsZero() && s.Now().Sub(j.Finished) >= retention {
			delete(s.Jobs, id)
		}
	}
}

func (s *Service) Close() {
	s.Mu.Lock()
	s.Closed = true
	for _, queue := range s.Imports {
		queue.cancelled = true
		queue.cancel()
	}
	for _, j := range s.Jobs {
		j.Cancel()
	}
	s.Mu.Unlock()
	s.WG.Wait()
}

// Existing ciphertext must never be paired with a freshly generated company key.
func (s *Service) VaultReady(st *State) bool {
	if len(st.Credentials) > 0 && len(st.WrappedKey) == 0 {
		return false
	}
	return s.Vault.Ready(st.Installation, st.Company, st.WrappedKey)
}

func (s *Service) VaultAvailable() bool { return s.Vault.Available() }

func (s *Service) presentDevice(ctx context.Context, q Command, v *View) Code {
	state, code := s.Store.ReadEquipment(ctx, q.Scope.Profile)
	if code != OK {
		return code
	}
	projectDeviceNames(&state)
	projected := DeviceByID(&state, v.Device.ID)
	if projected == nil {
		return Changed
	}
	devices := s.withPulse([]Device{*projected}, q.Scope.Profile, v)
	devices = s.withLive(devices, state.Credentials, q.Scope.Profile)
	v.Device = &devices[0]
	if q.Op == "inventory.get" {
		return readPulsePolicy(&state, q, v)
	}
	return OK
}
