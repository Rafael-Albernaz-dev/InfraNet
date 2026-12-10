package storage

import (
	"context"
	"database/sql"
	"time"

	"infradesktop/internal/modules/equipment"
)

func (s *Store) SaveAPRegistration(ctx context.Context, company string, device equipment.Device,
	credential uint64, sample *equipment.RadioReading,
) (*equipment.RadioReading, equipment.Code) {
	if !validRadioPublication(device, credential, sample) || !equipment.IsAPRegistration(sample) {
		return nil, equipment.Invalid
	}
	var result *equipment.RadioReading
	code := s.ppWrite(ctx, company, func(tx *sql.Tx) equipment.Code {
		target, code := ppTarget(ctx, tx, s.installation, company, device.ID, false)
		if code != equipment.OK {
			return code
		}
		if !radioPublicationMatchesTarget(target, device, credential) {
			return equipment.Revision
		}
		old, profile, code := radioCurrent(ctx, tx, device.ID)
		if code != equipment.OK {
			return code
		}
		result, code = mergeAPRegistration(old, sample, credential)
		if code != equipment.OK {
			return code
		}
		body, code := encodeRadioPublication(ctx, tx, device.ID, result)
		if code != equipment.OK {
			return code
		}
		applyRadioProfileContext(profile, result, device, credential)
		return writeRadioPublication(ctx, tx, device.ID, result.ID, body, profile)
	})
	return result, code
}

func mergeAPRegistration(old, sample *equipment.RadioReading, credential uint64) (*equipment.RadioReading, equipment.Code) {
	result := *sample
	if !sameRadioHistory(old, sample, credential) {
		return &result, equipment.OK
	}
	before, err := time.Parse(time.RFC3339Nano, equipment.APRegistrationAt(old))
	after, sampleErr := time.Parse(time.RFC3339Nano, sample.At)
	if err != nil || sampleErr != nil || !after.After(before) {
		return nil, equipment.Revision
	}
	if !equipment.IsAPRegistration(old) {
		// An AP that switched from station mode now has a valid Registration sample.
		if old.Perspective == "CPE" && old.Family == equipment.RadioRouterOSWirelessV6 {
			return &result, equipment.OK
		}
		return nil, equipment.ObservationIncompatible
	}
	result = *old
	result.ID, result.RegistrationAt, result.Clients = sample.ID, sample.At, sample.Clients
	result.HadClients = old.HadClients || len(sample.Clients) > 0
	result.Interfaces = mergeRegistrationInterfaces(old.Interfaces, sample.Interfaces)
	return &result, equipment.OK
}

func mergeRegistrationInterfaces(old, sample []equipment.RadioInterface) []equipment.RadioInterface {
	if len(old) == 0 {
		return sample
	}
	next := append([]equipment.RadioInterface{}, old...)
	for _, current := range sample {
		for i := range next {
			before := &next[i]
			if before.Name == current.Name && before.BSSID == current.BSSID {
				before.Clients = current.Clients
				before.SSID = current.SSID
				before.HadClients = before.HadClients || current.Clients != nil && *current.Clients > 0
				break
			}
		}
	}
	return next
}
