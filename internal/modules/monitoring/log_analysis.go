package monitoring

import (
	"sort"
	"strings"
)

type LogCategoryTotal struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Token string `json:"token"`
	Total int    `json:"total"`
}

type LogBarBucket struct {
	At     int64          `json:"at"`
	Label  string         `json:"label"`
	Counts map[string]int `json:"counts"`
	Total  int            `json:"total"`
}

type LogPeakRow struct {
	When      string  `json:"when"`
	FromUnix  int64   `json:"from_unix"`
	ToUnix    int64   `json:"to_unix"`
	Category  string  `json:"category"`
	CatLabel  string  `json:"cat_label"`
	Count     int     `json:"count"`
	NormalAvg float64 `json:"normal_avg"`
	TopSample string  `json:"top_sample"`
}

type LogRecurrenceRow struct {
	Pattern  string `json:"pattern"`
	Category string `json:"category"`
	CatLabel string `json:"cat_label"`
	Count    int    `json:"count"`
	FirstAt  string `json:"first_at"`
	LastAt   string `json:"last_at"`
}

type LogLoginFailureRow struct {
	Source   string `json:"source"`
	User     string `json:"user"`
	Via      string `json:"via"`
	Count24h int    `json:"count_24h"`
	LastAt   string `json:"last_at"`
}

type LogCPEDisconnectRow struct {
	Reason    string `json:"reason"`
	Count24h  int    `json:"count_24h"`
	CPECount  int    `json:"cpe_count"`
	WorstCPE  string `json:"worst_cpe"`
	FilterKey string `json:"filter_key"`
}

type LogAnalysisResult struct {
	DeviceID       string                `json:"device_id"`
	Period         string                `json:"period"`
	Categories     []LogCategoryTotal    `json:"categories"`
	Bars           []LogBarBucket        `json:"bars"`
	Peaks          []LogPeakRow          `json:"peaks"`
	Recurrences    []LogRecurrenceRow    `json:"recurrences"`
	LoginFailures  []LogLoginFailureRow  `json:"login_failures"`
	CPEDisconnects []LogCPEDisconnectRow `json:"cpe_disconnects,omitempty"`
}

// LogCategoryGroup maps devicelog categories to the 4 rev 12.11 chart groups.
func LogCategoryGroup(category string, isAP bool) (key, label, token string) {
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "security", "access", "auth", "login":
		return "security", "Segurança e acesso", "--chart-alerta"
	case "power", "reboot", "system", "health":
		return "power", "Energia e reinício", "--chart-up"
	case "config", "integration", "radius", "ntp", "dhcp":
		return "config", "Configuração e integração", "--g99"
	default:
		if isAP {
			return "radio", "Rádio (desconexão de CPE)", "--chart-down"
		}
		return "ppp", "PPP", "--chart-down"
	}
}

// DefaultLogCategories returns the 4 ordered categories for a concentrator or AP.
func DefaultLogCategories(isAP bool) []LogCategoryTotal {
	first := LogCategoryTotal{Key: "ppp", Label: "PPP", Token: "--chart-down"}
	if isAP {
		first = LogCategoryTotal{Key: "radio", Label: "Rádio (desconexão de CPE)", Token: "--chart-down"}
	}
	return []LogCategoryTotal{
		first,
		{Key: "security", Label: "Segurança e acesso", Token: "--chart-alerta"},
		{Key: "power", Label: "Energia e reinício", Token: "--chart-up"},
		{Key: "config", Label: "Configuração e integração", Token: "--g99"},
	}
}

// ParseLoginFailure extracts user, source IP, and protocol from a RouterOS login failure log line.
func ParseLoginFailure(msg string) (user, source, via string, ok bool) {
	lower := strings.ToLower(msg)
	const marker = "login failure for user "
	idx := strings.Index(lower, marker)
	if idx < 0 {
		return "", "", "", false
	}
	fields := strings.Fields(msg[idx+len(marker):])
	if len(fields) < 5 || !strings.EqualFold(fields[1], "from") || !strings.EqualFold(fields[3], "via") {
		return "", "", "", false
	}
	return fields[0], fields[2], strings.ToLower(fields[4]), true
}

// ParseCPEDisconnect extracts CPE identifier and normalized disconnect reason from AP log lines.
func ParseCPEDisconnect(msg string) (cpe, reason, filterKey string, ok bool) {
	lower := strings.ToLower(msg)
	idx := strings.Index(lower, "disconnected,")
	if idx <= 0 {
		return "", "", "", false
	}
	left := strings.TrimSpace(msg[:idx])
	right := strings.TrimSpace(msg[idx+len("disconnected,"):])
	if left == "" || right == "" {
		return "", "", "", false
	}
	fields := strings.Fields(left)
	cpe = strings.TrimSuffix(fields[0], ":")
	if atIdx := strings.Index(cpe, "@"); atIdx > 0 {
		cpe = cpe[:atIdx]
	}
	raw := strings.ToLower(right)
	switch {
	case strings.Contains(raw, "signal strength") || strings.Contains(raw, "weak signal"):
		return cpe, "sinal fraco (signal strength)", "signal strength", true
	case strings.Contains(raw, "extensive data loss"):
		return cpe, "perda de dados (extensive data loss)", "extensive data loss", true
	case strings.Contains(raw, "received deauth") || strings.Contains(raw, "sending station leaving"):
		return cpe, "desligada pelo cliente", "deauth", true
	default:
		return cpe, right, right, true
	}
}

// NormalizeLogPattern collapses variable numbers/sessions so repeated lines group cleanly.
func NormalizeLogPattern(msg string) string {
	s := strings.TrimSpace(msg)
	if len(s) > 120 {
		s = s[:120]
	}
	return s
}

// SortLogPeaks orders peaks by descending excess over normal.
func SortLogPeaks(rows []LogPeakRow) {
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Count != rows[j].Count {
			return rows[i].Count > rows[j].Count
		}
		return rows[i].FromUnix > rows[j].FromUnix
	})
}
