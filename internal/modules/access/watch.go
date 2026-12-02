package access

// InvalidationSignal returns a channel closed whenever authentication,
// session, company selection, or recovery state changes.
func (s *Service) InvalidationSignal() <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.invalidated == nil {
		s.invalidated = make(chan struct{})
	}
	return s.invalidated
}

func (s *Service) notifyInvalidation() {
	s.mu.Lock()
	s.notifyInvalidationLocked()
	s.mu.Unlock()
}

func (s *Service) notifyInvalidationLocked() {
	if s.invalidated != nil {
		close(s.invalidated)
		s.invalidated = make(chan struct{})
	}
}

func isReadOnlyAccessOp(op string) bool {
	switch op {
	case "access.bootstrap", "access.snapshot", "company.brand-get", "access.collector-users", "access.check-issued":
		return true
	default:
		return false
	}
}
