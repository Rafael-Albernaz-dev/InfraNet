package aidiag

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

const preparationTTL = 60 * time.Second
const maxNetworkContextBytes = 16 * 1024

type PreparationCache struct {
	mu      sync.Mutex
	entries map[string]cachedPreparation
}

type cachedPreparation struct {
	snapshot preparationSnapshot
	expires  time.Time
}

type preparationSnapshot struct {
	devices  []equipment.Device
	events   []domaidiag.StoredEvent
	sessions []domaidiag.StoredPPPoESession
}

type preparedQuestion struct {
	scope    string
	question string
	prompt   string
}

func (c *CLIConnector) prepareQuestion(
	ctx context.Context, req AskRequest, fallback preparedQuestion,
) (preparedQuestion, error) {
	prepCtx, cancel := context.WithTimeout(ctx, PrepareTimeout)
	defer cancel()
	prepared, err := c.loadQuestion(prepCtx, req, fallback)
	if errors.Is(prepCtx.Err(), context.DeadlineExceeded) {
		err = errors.New("passou de 10 s")
	}
	if err != nil {
		return prepared, fmt.Errorf("%s: %w", PhasePrepare.Label(), err)
	}
	return prepared, nil
}

func (c *CLIConnector) loadQuestion(
	ctx context.Context, req AskRequest, prepared preparedQuestion,
) (preparedQuestion, error) {
	scope := strings.TrimSpace(req.ScopeLabel)
	if scope == "" {
		scope = "Toda a empresa"
	}
	question := FilterSecrets(strings.TrimSpace(req.Question))
	if question == "" {
		question = "Pergunta indisponível"
	}
	scope = FilterSecrets(scope)
	prepared.scope = scope
	prepared.question = question

	reader := req.Reader
	if reader == nil {
		reader = c.reader
	}
	network := ""
	if reader != nil {
		snapshot, err := req.Cache.get(ctx, reader, req.Session.CompanyID, c.now)
		if err != nil {
			return prepared, err
		}
		network = networkContext(snapshot)
	}
	prepared.prompt = FilterSecrets(buildDiagnosticPrompt(scope, question) + network)
	return prepared, nil
}

func (c *PreparationCache) get(
	ctx context.Context, reader domaidiag.NetworkReader, company string, now func() time.Time,
) (preparationSnapshot, error) {
	if c == nil {
		return loadPreparation(ctx, reader, company)
	}
	c.mu.Lock()
	entry, found := c.entries[company]
	c.mu.Unlock()
	if found && now().Before(entry.expires) {
		return entry.snapshot, nil
	}
	snapshot, err := loadPreparation(ctx, reader, company)
	if err != nil {
		return snapshot, err
	}
	c.mu.Lock()
	if c.entries == nil {
		c.entries = make(map[string]cachedPreparation)
	}
	c.entries[company] = cachedPreparation{snapshot: snapshot, expires: now().Add(preparationTTL)}
	for id, value := range c.entries {
		if !now().Before(value.expires) {
			delete(c.entries, id)
		}
	}
	c.mu.Unlock()
	return snapshot, nil
}

func loadPreparation(ctx context.Context, reader domaidiag.NetworkReader, company string) (preparationSnapshot, error) {
	if reader == nil {
		return preparationSnapshot{}, nil
	}
	devices, devCode := reader.ListDevices(ctx, company)
	if devCode != domaidiag.CodeOK {
		return preparationSnapshot{}, fmt.Errorf("inventário indisponível (%s)", devCode)
	}
	events, eventCode := reader.ListEvents(ctx, company, "", 24*time.Hour, "")
	if eventCode != domaidiag.CodeOK {
		return preparationSnapshot{}, fmt.Errorf("eventos indisponíveis (%s)", eventCode)
	}
	sessions, sessionCode := reader.ListPPPoESessions(ctx, company, "")
	if sessionCode != domaidiag.CodeOK {
		return preparationSnapshot{}, fmt.Errorf("sessões PPP indisponíveis (%s)", sessionCode)
	}
	return preparationSnapshot{devices: devices, events: events, sessions: sessions}, nil
}

func networkContext(snapshot preparationSnapshot) string {
	names := make(map[string]string, len(snapshot.devices))
	for _, d := range snapshot.devices {
		names[d.ID] = deviceLabel(d)
	}
	parents := confirmedParents(snapshot)
	mapLines, summary := networkLines(snapshot, names, parents)
	return FilterSecrets(fitNetworkContext(mapLines, summary))
}

func deviceLabel(d equipment.Device) string {
	for _, candidate := range []string{d.Name, d.Address, d.Identity, d.ID} {
		if trimmed := strings.TrimSpace(candidate); trimmed != "" {
			return trimmed
		}
	}
	return "equipamento"
}

func confirmedParents(s preparationSnapshot) map[string]string {
	aps := map[string]string{}
	parents := map[string]string{}
	for _, d := range s.devices {
		if d.Role == equipment.RoleAP {
			addUnique(aps, d.Name, d.ID)
			aps[d.ID] = d.ID
		}
	}
	byLogin := map[string]string{}
	for _, row := range s.sessions {
		if ap := aps[row.AccessPoint]; ap != "" {
			addUnique(byLogin, row.Login, ap)
			if row.DeviceID != "" {
				addUnique(parents, ap, row.DeviceID)
			}
		}
	}
	for _, d := range s.devices {
		if d.CPELogin != nil {
			parents[d.ID] = byLogin[d.CPELogin.Login]
		}
	}
	return parents
}

func addUnique(values map[string]string, key, value string) {
	if prior, exists := values[key]; exists && prior != value {
		values[key] = ""
		return
	}
	values[key] = value
}

func networkLines(s preparationSnapshot, names, parents map[string]string) ([]string, []string) {
	groups := map[string]int{}
	var lines, summary []string
	for _, device := range s.devices {
		group := "-"
		if device.GroupID != "" {
			if groups[device.GroupID] == 0 {
				groups[device.GroupID] = len(groups) + 1
			}
			group = fmt.Sprintf("G%d", groups[device.GroupID])
		}
		parent := names[parents[device.ID]]
		if parent == "" {
			parent = "-"
		}
		ip := strings.TrimSpace(device.Address)
		if ip == "" {
			ip = "-"
		}
		label := names[device.ID]
		lines = append(lines, fmt.Sprintf("%s %s %s %s %s\n", label, ip, roleCode(device.Role), group, parent))
		if device.Pulse != nil && strings.EqualFold(device.Pulse.State, "offline") {
			summary = append(summary, fmt.Sprintf("%s (%s) fora\n", label, ip))
		}
	}
	return lines, append(summary, eventSummary(s.events, names)...)
}

func roleCode(role equipment.Role) string {
	switch role {
	case equipment.RoleAP:
		return "AP"
	case equipment.RoleConcentrator:
		return "PPP"
	case equipment.RoleCPE:
		return "CPE"
	case equipment.RolePTP:
		return "PTP"
	default:
		return "-"
	}
}

func eventSummary(events []domaidiag.StoredEvent, names map[string]string) []string {
	drops := map[string]uint64{}
	open := map[string]int{}
	for _, event := range events {
		if isLegacyEmptyLogGap(event) {
			continue
		}
		target := names[event.DeviceID]
		if target == "" {
			target = "rede"
		}
		if strings.EqualFold(event.Kind, "PPP_SESSION") || strings.EqualFold(event.Kind, "session_drop") {
			drops[target] += max(1, event.Count)
		}
		if event.EndedAt == "" && openAlertKind(event.Kind) {
			open[target]++
		}
	}
	var lines []string
	for name, count := range drops {
		lines = append(lines, fmt.Sprintf("%s quedas=%d\n", name, count))
	}
	for name, count := range open {
		lines = append(lines, fmt.Sprintf("%s alertas_abertos=%d\n", name, count))
	}
	sort.Strings(lines)
	return lines
}

func isLegacyEmptyLogGap(ev domaidiag.StoredEvent) bool {
	return strings.EqualFold(ev.Kind, "LOG_GAP") && strings.TrimSpace(ev.Reason) == ""
}

func openAlertKind(kind string) bool {
	switch strings.ToUpper(kind) {
	case "OFFLINE", "COLLECTION_GAP", "LOG_GAP", "PORT_DOWN", "NO_NETWORK", "NO_EDGE_ACCESS", "VPN_DOWN", "ROUTE_DOWN":
		return true
	default:
		return false
	}
}

func fitNetworkContext(lines, summary []string) string {
	var out strings.Builder
	out.WriteString("\n\nMAPA (equipamento ip papel grupo pai; PPP=concentrador; -=sem evidência)\n")
	const summaryHeading = "RESUMO DAS ÚLTIMAS 24 h\n"
	appendContextLines(&out, lines, maxNetworkContextBytes-len(summaryHeading)-1024)
	out.WriteString(summaryHeading)
	appendContextLines(&out, summary, maxNetworkContextBytes)
	return out.String()
}

func appendContextLines(out *strings.Builder, lines []string, limit int) {
	const truncated = "Demais registros omitidos por tamanho.\n"
	for _, line := range lines {
		if out.Len()+len(line)+len(truncated) > limit {
			out.WriteString(truncated)
			return
		}
		out.WriteString(line)
	}
}
