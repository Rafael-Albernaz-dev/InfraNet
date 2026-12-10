package equipment

import "time"

const APSavedSignalMaxAge = 15 * time.Minute

func APSavedSignalFresh(value string, now time.Time) bool {
	at, err := time.Parse(time.RFC3339Nano, value)
	return err == nil && !at.After(now) && now.Sub(at) <= APSavedSignalMaxAge
}

type APStation struct {
	AP        string `json:"ap_id"`
	MAC       string `json:"mac"`
	Interface string `json:"interface"`
	BSSID     string `json:"bssid"`
}

type APStationSignal struct {
	RX   *float64 `json:"rx,omitempty"`
	TX   *float64 `json:"tx,omitempty"`
	Seen bool     `json:"seen"`
	At   string   `json:"at,omitempty"`
	Code Code     `json:"code,omitempty"`
}

func (s APStation) Valid() bool {
	// ignored: the station key was already normalized when the link was saved.
	_, validMAC := RadioMAC(s.MAC)
	// ignored: only the address validity matters here.
	_, validBSSID := RadioMAC(s.BSSID)
	return validMAC && validBSSID && s.Interface != "" && len(s.Interface) <= 255
}

func (s APStation) Signal(reading *RadioReading) APStationSignal {
	var signal APStationSignal
	if !IsAPRegistration(reading) || !reading.Compatible {
		return signal
	}
	signal.At = APRegistrationAt(reading)
	for _, client := range reading.Clients {
		if client.MAC == s.MAC && client.Interface == s.Interface && client.BSSID == s.BSSID {
			signal.Seen = true
			for _, metric := range client.Metrics {
				if metric.Quality != "unavailable" && metric.Unit == "dBm" {
					switch metric.Name {
					case "signal":
						signal.RX = &metric.Value
					case "remote_signal":
						signal.TX = &metric.Value
					}
				}
			}
			break
		}
	}
	return signal
}
