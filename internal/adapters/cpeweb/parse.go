package cpeweb

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"golang.org/x/net/html"
	"infradesktop/internal/modules/equipment"
)

type airStatusData struct {
	Host struct {
		Model    string      `json:"devmodel"`
		Firmware string      `json:"fwversion"`
		Mode     string      `json:"netrole"`
		Uptime   json.Number `json:"uptime"`
	} `json:"host"`
	Wireless struct {
		Mode      string          `json:"mode"`
		APMAC     string          `json:"apmac"`
		Frequency json.RawMessage `json:"frequency"`
		Signal    json.Number     `json:"signal"`
		Noise     json.Number     `json:"noisef"`
		CCQ       json.Number     `json:"ccq"`
		TXRate    json.Number     `json:"txrate"`
		RXRate    json.Number     `json:"rxrate"`
	} `json:"wireless"`
	Interfaces []struct {
		Name string `json:"ifname"`
		MAC  string `json:"hwaddr"`
	} `json:"interfaces"`
}

func parseAirOS(body []byte) (*equipment.RadioReading, equipment.Code) {
	var status airStatusData
	if err := json.Unmarshal(body, &status); err != nil {
		return nil, equipment.Partial
	}
	if !strings.HasPrefix(status.Host.Firmware, "v6.") || !equipment.ValidText(status.Host.Model, 128) ||
		status.Host.Model == "" || !equipment.ValidText(status.Host.Firmware, 160) {
		return nil, equipment.RadioCodeUnsupported
	}
	reading := newReading(equipment.RadioAirOSV6, "Ubiquiti")
	reading.Model, reading.Version = status.Host.Model, status.Host.Firmware
	reading.NetworkMode = networkMode(status.Host.Mode)
	reading.Mode = status.Wireless.Mode
	reading.APBSSID, _ = equipment.RadioMAC(status.Wireless.APMAC) // ignored: invalid optional MAC stays empty.
	if uptime, err := status.Host.Uptime.Int64(); err == nil && uptime >= 0 {
		reading.DeviceUptime = strconv.FormatInt(uptime, 10) + "s"
	}
	for _, iface := range status.Interfaces {
		if iface.Name == "ath0" {
			reading.WirelessMAC, _ = equipment.RadioMAC(iface.MAC) // ignored: invalid optional MAC stays empty.
			break
		}
	}
	addAirMetrics(reading, status)
	return reading, equipment.OK
}

func addAirMetrics(r *equipment.RadioReading, s airStatusData) {
	w := s.Wireless
	for _, v := range []struct {
		name, unit string
		value      json.Number
		scale      float64
	}{
		{"frequency", "MHz", airOSFrequency(w.Frequency), 1}, {"signal", "dBm", w.Signal, 1}, {"noise", "dBm", w.Noise, 1},
		{"ccq", "%", w.CCQ, 10}, {"rate_tx", "Mbps", w.TXRate, 1}, {"rate_rx", "Mbps", w.RXRate, 1},
	} {
		if number, err := v.value.Float64(); err == nil {
			r.Metrics = append(r.Metrics, equipment.RadioMetric{Name: v.name, Unit: v.unit, Value: number / v.scale, Quality: "reported"})
		}
	}
}

func airOSFrequency(raw json.RawMessage) json.Number {
	var value string
	if json.Unmarshal(raw, &value) == nil {
		return json.Number(strings.TrimSpace(strings.TrimSuffix(value, "MHz")))
	}
	return json.Number(raw)
}

func newReading(family equipment.RadioFamily, manufacturer string) *equipment.RadioReading {
	return &equipment.RadioReading{
		Family: family, Manufacturer: manufacturer, Perspective: "CPE",
		Clients: []equipment.RadioClient{}, Interfaces: []equipment.RadioInterface{}, Metrics: []equipment.RadioMetric{},
	}
}

func networkMode(value string) equipment.CPENetworkMode {
	value = strings.ToLower(strings.TrimSpace(value))
	switch {
	case value == "router", value == "soho", strings.HasPrefix(value, "cliente provedor"), strings.HasPrefix(value, "wisp"):
		return equipment.CPENetworkRouter
	case value == "bridge", strings.HasPrefix(value, "cliente bridge"):
		return equipment.CPENetworkBridge
	default:
		return ""
	}
}

var womVersion = regexp.MustCompile(`^\d+(?:\.\d+){1,3}[a-zA-Z]?$`)

func parseWOM(body []byte) (*equipment.RadioReading, equipment.Code) {
	node, err := html.Parse(bytes.NewReader(body))
	if err != nil {
		return nil, equipment.Partial
	}
	r := newReading(equipment.RadioIntelbrasWOM, "Intelbras")
	for row := range node.Descendants() {
		if row.Data != "tr" || row.Type != html.ElementNode {
			continue
		}
		readWOMRow(r, row)
	}
	if !womVersion.MatchString(r.Version) {
		return nil, equipment.Partial
	}
	return r, equipment.OK
}

func readWOMRow(r *equipment.RadioReading, row *html.Node) {
	cells := []string{}
	for child := row.FirstChild; child != nil; child = child.NextSibling {
		if child.Type == html.ElementNode && child.Data == "td" {
			cells = append(cells, womText(child))
		}
	}
	if len(cells) < 2 {
		return
	}
	key, value := cells[0], cells[1]
	switch {
	case strings.Contains(key, "lang.IndexPage.FirmwareVersion"):
		r.Version = value
	case strings.Contains(key, "lang.IndexPage.OpMode"):
		r.NetworkMode = networkMode(value)
	}
}

func womText(node *html.Node) string {
	var result strings.Builder
	for child := range node.Descendants() {
		if child.Type == html.TextNode {
			result.WriteString(child.Data)
		}
	}
	return strings.TrimSpace(result.String())
}
