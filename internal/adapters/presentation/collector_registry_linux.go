package presentation

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/knownhosts"
	"infradesktop/internal/adapters/collectorssh"
	"infradesktop/internal/adapters/ipc"
)

const collectorLoginTimeout = 5 * time.Second

func collectorSiteID(server ipc.DesktopCollector) string {
	value := collectorssh.Server{Host: server.Host, Port: server.Port}
	sum := sha256.Sum256([]byte(strings.ToLower(value.Address()) + "|" + server.Fingerprint + "|" + server.User))
	return hex.EncodeToString(sum[:8])
}

func (c *collectorDesktop) siteClient(id string, server ipc.DesktopCollector) (*ipc.AccountClient, error) {
	endpoint, grant, err := ipc.RegisteredCollectorTarget(c.dir, id, server)
	if err != nil {
		return nil, err
	}
	return ipc.NewCollectorAccountClient(endpoint, grant, c.uid)
}

func (c *collectorDesktop) saveSite(next collectorConfiguration) error {
	if err := saveCollectorConfiguration(c.dir, next); err != nil {
		return err
	}
	if c.config.ActiveCollector != next.ActiveCollector || c.config.SelectedCompany != next.SelectedCompany {
		c.closeCollectorHealth()
	}
	c.config = next
	return nil
}

func sameCollectorCompanies(current, next collectorConfiguration) bool {
	return current.SelectedCompany == next.SelectedCompany && maps.Equal(current.Companies, next.Companies)
}

func (c *collectorDesktop) withSite(id string, server ipc.DesktopCollector, view Result) collectorConfiguration {
	next := c.config
	next.LocalCompanies = slices.Clone(c.localCompanies)
	next.Servers = maps.Clone(c.config.Servers)
	next.Companies = maps.Clone(c.config.Companies)
	if next.Servers == nil {
		next.Servers = make(map[string]ipc.DesktopCollector)
	}
	if next.Companies == nil {
		next.Companies = make(map[string]ipc.DesktopCollectorCompany)
	}
	next.Servers[id] = server
	for _, company := range view.Companies {
		next.Companies[company.ID] = ipc.DesktopCollectorCompany{
			Name: company.Name, Collector: id, Role: view.CollectorRole,
		}
	}
	return next
}

func (c *collectorDesktop) pinSite(server ipc.DesktopCollector, key ssh.PublicKey) (string, error) {
	if !c.acceptsHostFingerprint(collectorssh.Server{Host: server.Host, Port: server.Port}, server.Fingerprint) ||
		ssh.FingerprintSHA256(key) != server.Fingerprint {
		return "", errors.New("collector server identity changed")
	}
	id := collectorSiteID(server)
	addr := collectorssh.Server{Host: server.Host, Port: server.Port}
	pin := knownhosts.Line([]string{addr.Address()}, key)
	err := writeCollectorFile(filepath.Join(c.dir, id), "known_hosts", []byte(pin+"\n"))
	return id, err
}

func (a *App) migrateLegacySite(c *collectorDesktop, ctx context.Context, view Result) error {
	endpoint, err := ipc.DesktopCollectorEndpoint(c.dir, c.config.Host, filepath.Join(c.dir, "collector_ed25519"))
	if err != nil {
		return err
	}
	verify, err := knownhosts.New(endpoint.KnownHostsFile)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, collectorLoginTimeout)
	defer cancel()
	addr := collectorssh.Server{Host: endpoint.Host, Port: 22}
	a.mu.Unlock()
	hostKey, err := addr.KnownHostKey(ctx, verify)
	a.mu.Lock()
	if err != nil {
		return err
	}
	server := ipc.DesktopCollector{Host: addr.Host, Port: addr.Port, Fingerprint: ssh.FingerprintSHA256(hostKey), User: view.Name}
	id, err := c.pinSite(server, hostKey)
	if err != nil {
		return err
	}
	client, err := c.copyLegacyIdentity(endpoint.IdentityFile, id, server)
	if err != nil {
		return err
	}
	defer client.CloseCollectorRelay()
	next := c.withSite(id, server, view)
	next.ActiveCollector, next.SelectedCompany = id, view.Profile
	return c.saveSite(next)
}

func (c *collectorDesktop) copyLegacyIdentity(keyFile, id string, server ipc.DesktopCollector) (*ipc.AccountClient, error) {
	key, err := readCollectorPrivateKey(keyFile)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	if err := writeCollectorFile(filepath.Join(c.dir, id), filepath.Base(keyFile), key); err != nil {
		return nil, err
	}
	client, err := c.siteClient(id, server)
	if err != nil {
		return nil, err
	}
	return client, client.MigrateCollectorGrant(ipc.DesktopCollectorGrantDir(c.dir))
}

func (c *collectorDesktop) hasRegisteredGrant(id string) bool {
	info, err := os.Lstat(filepath.Join(c.dir, id, "remembered"))
	return err == nil && info.Mode().IsRegular() && info.Mode().Perm() == 0600
}

func (c *collectorDesktop) pinnedFingerprint(addr collectorssh.Server) string {
	for _, site := range c.config.Servers {
		if strings.EqualFold(site.Host, addr.Host) && site.Port == addr.Port {
			return site.Fingerprint
		}
	}
	return ""
}

func (c *collectorDesktop) acceptsHostFingerprint(addr collectorssh.Server, fingerprint string) bool {
	for _, site := range c.config.Servers {
		if strings.EqualFold(site.Host, addr.Host) && site.Port == addr.Port && site.Fingerprint != fingerprint {
			return false
		}
	}
	return true
}
