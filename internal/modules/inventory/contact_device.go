package inventory

import "context"

type contactDeviceStore interface {
	ReadContactDevice(context.Context, string, string) (State, Code)
	ReadContactCredential(context.Context, string, string) (State, Code)
	UpdateContactDevice(context.Context, string, string, func(*State) Code) Code
}

func (s *Service) ContactDevice(ctx context.Context, profile, id string) (State, Code) {
	if store, ok := s.Store.(contactDeviceStore); ok {
		return store.ReadContactDevice(ctx, profile, id)
	}
	return s.Store.ReadEquipment(ctx, profile)
}

func (s *Service) ContactCredential(ctx context.Context, profile, id string) (State, Code) {
	if store, ok := s.Store.(contactDeviceStore); ok {
		return store.ReadContactCredential(ctx, profile, id)
	}
	return s.Store.ReadEquipment(ctx, profile)
}

func (s *Service) UpdateContactDevice(ctx context.Context, profile, id string, update func(*State) Code) Code {
	if store, ok := s.Store.(contactDeviceStore); ok {
		return store.UpdateContactDevice(ctx, profile, id, update)
	}
	return s.Store.UpdateEquipment(ctx, profile, update)
}
