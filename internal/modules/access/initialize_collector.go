package access

import "context"

type CollectorSetup struct {
	CompanyID, Company, Admin, Password string
	Machine                             Machine
}

// InitializeCollector claims an empty collector for the trusted bootstrap computer.
func (s *Service) InitializeCollector(ctx context.Context, setup CollectorSetup) (View, Code) {
	if !ValidName(setup.Admin) || !ValidName(setup.Company) || !ValidPassword(setup.Password) || !ValidCompanyID(setup.CompanyID) {
		return View{}, Invalid
	}
	select {
	case s.kdf <- struct{}{}:
		defer func() { <-s.kdf }()
	default:
		return View{}, Busy
	}
	password, code := s.crypto.Hash(setup.Password)
	if code != OK {
		return View{}, code
	}
	recovery, code := s.crypto.Token()
	if code != OK {
		return View{}, code
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	code = s.store.Update(ctx, func(st *State) Code {
		if st.Account != nil || len(st.Companies) != 0 || len(st.Machines) != 0 {
			return Conflict
		}
		st.Account = &Account{
			Name: setup.Admin, Password: password, Recovery: s.crypto.Digest(recovery),
			Theme: "light", Epoch: 1, Profile: setup.CompanyID,
		}
		st.Companies = []Company{{ID: setup.CompanyID, Name: setup.Company}}
		st.Machines = []Machine{setup.Machine}
		return OK
	})
	if code != OK {
		return View{}, code
	}
	return View{Recovery: recovery, Theme: "light"}, OK
}
