package storage

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"os"
	"time"
)

type companyIO struct {
	company string
	owner   *Store
	batch   companyBatch
	reader  *companyMonitoringReader
}

func (s *Store) prepareCompanyIO(company string, info os.FileInfo) (*companyIO, error) {
	if company == "" {
		return nil, nil
	}
	path, err := s.unitPath(company)
	if err != nil {
		return nil, err
	}
	reader, err := newCompanyMonitoringReader(path, info)
	if err != nil {
		return nil, err
	}
	return &companyIO{company: company, owner: s, reader: reader}, nil
}

func (s *Store) findCompanyIO(ctx context.Context, company string) *companyIO {
	if !s.collector || s.pinnedCompany {
		state := s.activeIO.Load()
		if state != nil && state.company == company {
			return state
		}
		return nil
	}
	if value, ok := s.collectorIO.Load(company); ok {
		state, _ := value.(*companyIO) // ignored: the registry contains only company I/O handles.
		return state
	}
	if ctx.Err() != nil {
		return nil
	}
	unit := s.openCollectionCompanyForIO(ctx, company)
	if unit == nil {
		return nil
	}
	return unit.activeIO.Load()
}

func (s *Store) closeCompanyIO() error {
	state := s.activeIO.Swap(nil)
	if state == nil {
		return nil
	}
	state.batch.stop()
	return errors.Join(state.reader.close(), s.flushCompanyWrites(&state.batch))
}

func (s *Store) replaceActiveUnit(db *sql.DB, company string, info os.FileInfo, state *companyIO) {
	err := s.closeCompanyIO()
	if s.unit != nil {
		err = errors.Join(err, s.unit.Close())
	}
	if err != nil {
		log.Printf("closing previous company: %v", err)
	}
	s.unit, s.unitID, s.unitInfo = db, company, info
	s.presenceCache = nil
	s.lastPulseGC = time.Time{}
	s.lastSamplePrune = time.Time{}
	s.eventsClean = false
	s.activeIO.Store(state)
}
