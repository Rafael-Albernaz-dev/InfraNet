package aidiag

import (
	"strings"

	domaidiag "infradesktop/internal/modules/aidiag"
	"infradesktop/internal/modules/equipment"
)

type outSession struct {
	Equipamento         string            `json:"equipamento,omitempty"`
	AP                  string            `json:"ap,omitempty"`
	Cliente             string            `json:"cliente"`
	Nome                string            `json:"nome,omitempty"`
	IP                  string            `json:"ip,omitempty"`
	MAC                 string            `json:"mac,omitempty"`
	Uptime              string            `json:"uptime,omitempty"`
	Estado              string            `json:"estado,omitempty"`
	Bloqueado           bool              `json:"bloqueado"`
	Plano               string            `json:"plano"`
	LimiteDownload      string            `json:"limite_download,omitempty"`
	LimiteUpload        string            `json:"limite_upload,omitempty"`
	LimitePlanoDownload string            `json:"limite_plano_download,omitempty"`
	LimitePlanoUpload   string            `json:"limite_plano_upload,omitempty"`
	Download            *equipment.PPRate `json:"download_bps"`
	Upload              *equipment.PPRate `json:"upload_bps"`
}

func diagnosticSession(sess domaidiag.StoredPPPoESession, byID map[string]equipment.Device) outSession {
	equip := ""
	if dev, ok := byID[sess.DeviceID]; ok {
		equip = FilterSecrets(deviceLabel(dev))
	}
	nome := ""
	if clientName := strings.TrimSpace(sess.Client); clientName != "" && clientName != sess.Login {
		nome = FilterSecrets(clientName)
	}
	plan := strings.TrimSpace(sess.Profile)
	if plan == "" {
		plan = "sem cadastro local no roteador"
	}
	return outSession{
		Equipamento:         equip,
		AP:                  FilterSecrets(strings.TrimSpace(sess.AccessPoint)),
		Cliente:             FilterSecrets(strings.TrimSpace(sess.Login)),
		Nome:                nome,
		IP:                  FilterSecrets(strings.TrimSpace(sess.Address)),
		MAC:                 FilterSecrets(strings.TrimSpace(sess.CallerID)),
		Uptime:              FilterSecrets(strings.TrimSpace(sess.Uptime)),
		Estado:              FilterSecrets(strings.TrimSpace(sess.State)),
		Bloqueado:           sess.Blocked,
		Plano:               FilterSecrets(plan),
		LimiteDownload:      FilterSecrets(sess.DownloadLimit),
		LimiteUpload:        FilterSecrets(sess.UploadLimit),
		LimitePlanoDownload: FilterSecrets(sess.ProfileDownloadLimit),
		LimitePlanoUpload:   FilterSecrets(sess.ProfileUploadLimit),
		Download:            sess.Download,
		Upload:              sess.Upload,
	}
}
