package ipc

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const CollectorConfigName = "collector.json"

type CollectorConfiguration struct {
	LocalCompanies  []Company `json:"local_companies,omitempty"`
	LogoutPending   []string  `json:"logout_pending,omitempty"`
	Host            string
	MigratedAt      time.Time
	OnServer        bool
	SelectedCompany string                             `json:"selected_company,omitempty"`
	ActiveCollector string                             `json:"active_collector,omitempty"`
	Servers         map[string]DesktopCollector        `json:"servers,omitempty"`
	Companies       map[string]DesktopCollectorCompany `json:"companies,omitempty"`
}

type DesktopCollector struct {
	Host        string `json:"host"`
	Port        uint16 `json:"port"`
	Fingerprint string `json:"fingerprint"`
	User        string `json:"user"`
}

type DesktopCollectorCompany struct {
	Name      string `json:"name"`
	Collector string `json:"collector"`
	Role      string `json:"role"`
}

func ReadCollectorConfiguration(dir string, uid uint32) (CollectorConfiguration, error) {
	path := filepath.Join(dir, CollectorConfigName)
	var config CollectorConfiguration
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return config, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || !owned(info, uid) {
		return config, errUnsafe
	}
	const limit = 128 << 10
	body, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return config, err
	}
	if len(body) > limit {
		return config, errUnsafe
	}
	return config, json.Unmarshal(body, &config)
}

// DesktopCollectorTarget returns the selected authenticated endpoint and its private grant location.
func DesktopCollectorTarget(config CollectorConfiguration, dir string) (CollectorEndpoint, string, error) {
	if config.ActiveCollector == "" {
		endpoint, err := DesktopCollectorEndpoint(dir, config.Host, filepath.Join(dir, "collector_ed25519"))
		return endpoint, DesktopCollectorGrantDir(dir), err
	}
	server, found := config.Servers[config.ActiveCollector]
	if !found {
		return CollectorEndpoint{}, "", errUnsafe
	}
	return RegisteredCollectorTarget(dir, config.ActiveCollector, server)
}

func RegisteredCollectorTarget(dir, id string, server DesktopCollector) (CollectorEndpoint, string, error) {
	if !registeredCollectorID.MatchString(id) || server.Port == 0 || !strings.HasPrefix(server.Fingerprint, "SHA256:") {
		return CollectorEndpoint{}, "", errUnsafe
	}
	siteDir := filepath.Join(dir, id)
	return CollectorEndpoint{
		Host: server.Host, Port: server.Port, IdentityFile: filepath.Join(siteDir, "collector_ed25519"),
		KnownHostsFile: filepath.Join(siteDir, "known_hosts"),
	}, siteDir, nil
}

func DesktopCollectorEndpoint(dir, host, key string) (CollectorEndpoint, error) {
	trusted := filepath.Join(dir, "collector_known_hosts")
	// ignored: absence selects the pre-existing user trust file during legacy migration.
	if _, err := os.Lstat(trusted); os.IsNotExist(err) {
		home, err := os.UserHomeDir()
		if err != nil {
			return CollectorEndpoint{}, err
		}
		trusted = filepath.Join(home, ".ssh", "known_hosts")
	}
	return CollectorEndpoint{Host: strings.TrimSpace(host), IdentityFile: key, KnownHostsFile: trusted}, nil
}

func DesktopCollectorGrantDir(dir string) string {
	return filepath.Join(dir, "collector-remote")
}
