package presentation

import (
	"encoding/json"
	"errors"
	"infradesktop/internal/modules/equipment"
	"io"
)

func writeJSONValues(w io.Writer, values []any, first *bool) string {
	for _, v := range values {
		if !*first {
			if _, err := io.WriteString(w, ","); err != nil {
				return "EXPORT_UNAVAILABLE"
			}
		}
		*first = false
		b, _ := json.Marshal(v)
		if _, err := w.Write(b); err != nil {
			return "EXPORT_UNAVAILABLE"
		}
	}
	return "OK"
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

// Every publication boundary revalidates ALL retained inputs through the daemon.
func (a *App) checkPPExportLocked(p, act, device, target, base string) string {
	if base != "" {
		return a.ppCallLocked(
			"pppoe.compare", p, act,
			equipment.PPInput{DeviceID: device, BaseID: base, TargetID: target},
		).Code
	}
	return a.ppCallLocked(
		"pppoe.observation-get", p, act,
		equipment.PPInput{DeviceID: device, ObservationID: target},
	).Code
}

type ppLimitWriter struct {
	w       io.Writer
	n       int
	maximum int
}

func (w *ppLimitWriter) Write(b []byte) (int, error) {
	maximum := w.maximum
	if maximum == 0 {
		maximum = ppExportBytes
	}
	if len(b) > maximum-w.n {
		return 0, errors.New("export limit")
	}
	n, e := w.w.Write(b)
	w.n += n
	return n, e
}
