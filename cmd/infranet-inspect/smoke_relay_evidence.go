package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

const relayRecoveryLimit = 3 * time.Second

// This input carries only the result of the external journal and UI observers.
// Reading the SSH service journal does not require privileges in the smoke CLI.
type relaySmokeEvidence struct {
	StartedAt     time.Time  `json:"started_at"`
	ObservedAt    time.Time  `json:"observed_at"`
	Logins        *int       `json:"logins"`
	Preauth       *int       `json:"preauth"`
	InterruptedAt *time.Time `json:"interrupted_at,omitempty"`
	WarningAt     *time.Time `json:"warning_at,omitempty"`
	RecoveredAt   *time.Time `json:"recovered_at,omitempty"`
}

func applyRelayEvidence(report *smokeReport, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	d := json.NewDecoder(io.LimitReader(f, 4096))
	d.DisallowUnknownFields()
	var e relaySmokeEvidence
	if err := d.Decode(&e); err != nil {
		return fmt.Errorf("evidência do relay inválida: %w", err)
	}
	var extra any
	if err := d.Decode(&extra); !errors.Is(err, io.EOF) || !e.matchesCapture(report) {
		return fmt.Errorf("evidência do relay fora da janela do coletor ou inválida")
	}
	for i, c := range report.Cases {
		switch c.Journey {
		case "Logins SSH do relay":
			report.Cases[i] = e.loginsCase()
		case "Queda e retorno do relay":
			if e.InterruptedAt != nil {
				report.Cases[i] = e.recoveryCase(c.Journey)
			}
		}
	}
	return nil
}

func (e relaySmokeEvidence) matchesCapture(report *smokeReport) bool {
	start, err := time.Parse(time.RFC3339Nano, report.CaptureStartedAt)
	if err != nil {
		return false
	}
	expires, err := time.Parse(time.RFC3339Nano, report.CaptureExpiresAt)
	if err != nil || e.Logins == nil || e.Preauth == nil || *e.Logins < 0 || *e.Preauth < 0 {
		return false
	}
	return e.StartedAt.Equal(start) && e.ObservedAt.After(start) && !e.ObservedAt.After(expires)
}

func (e relaySmokeEvidence) loginsCase() smokeCase {
	status := "PASS"
	if *e.Logins > 10 || *e.Preauth != 0 {
		status = "FALHOU"
	}
	seconds := int(e.ObservedAt.Sub(e.StartedAt) / time.Second)
	return smokeCase{Journey: "Logins SSH do relay", Status: status, Reason: fmt.Sprintf(
		"ssh.service na janela medida de %d s: %d logins e %d preauth.", seconds, *e.Logins, *e.Preauth)}
}

func (e relaySmokeEvidence) recoveryCase(journey string) smokeCase {
	result := smokeCase{Journey: journey, Status: "FALHOU", Reason: "Recuperação fora do prazo ou sequência de eventos incompleta."}
	if e.InterruptedAt == nil || e.RecoveredAt == nil || e.InterruptedAt.Before(e.StartedAt) ||
		!e.RecoveredAt.After(*e.InterruptedAt) || e.RecoveredAt.After(e.ObservedAt) {
		return result
	}
	recovery := e.RecoveredAt.Sub(*e.InterruptedAt)
	if e.WarningAt == nil {
		if recovery <= relayRecoveryLimit {
			result.Status = "PASS"
			result.Reason = fmt.Sprintf("Próxima leitura OK em %.3f s, sem aviso.", recovery.Seconds())
		}
		return result
	}
	if e.WarningAt.Before(*e.InterruptedAt) || !e.RecoveredAt.After(*e.WarningAt) {
		return result
	}
	result.Status = "PASS"
	result.Reason = fmt.Sprintf("Aviso após %.3f s e recuperação após %.3f s.",
		e.WarningAt.Sub(*e.InterruptedAt).Seconds(), recovery.Seconds())
	return result
}
