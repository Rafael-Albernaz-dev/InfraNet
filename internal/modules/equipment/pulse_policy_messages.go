package equipment

import "fmt"

func (p PulsePolicy) RangeError() string {
	fields := []struct {
		label, unit     string
		value, min, max int
	}{
		{"Ping a cada", "s", p.PingSeconds, PulsePingMin, PulsePingMax},
		{"OFFLINE depois de", "pings", p.LossesToOffline, PulseLossesMin, PulseLossesMax},
		{"Leitura por SSH a cada", "s", p.ReadSeconds, PulseReadMin, PulseReadMax},
	}
	for _, f := range fields {
		if f.value == 0 {
			continue
		}
		if f.value < f.min {
			return fmt.Sprintf("%s: mínimo %d %s. Valores menores esperam a medição de capacidade do coletor.", f.label, f.min, f.unit)
		}
		if f.value > f.max {
			return fmt.Sprintf("%s: máximo %d %s.", f.label, f.max, f.unit)
		}
	}
	return ""
}

func IsPulsePolicyRangeError(message string) bool {
	if message == "" {
		return false
	}
	examples := [...]PulsePolicy{
		{PingSeconds: PulsePingMin - 1}, {PingSeconds: PulsePingMax + 1},
		{LossesToOffline: PulseLossesMin - 1}, {LossesToOffline: PulseLossesMax + 1},
		{ReadSeconds: PulseReadMin - 1}, {ReadSeconds: PulseReadMax + 1},
	}
	for _, example := range examples {
		if message == example.RangeError() {
			return true
		}
	}
	return false
}
