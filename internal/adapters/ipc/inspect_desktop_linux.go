package ipc

import (
	"errors"
	"os"
)

// NewDesktopInspectClient follows the collector selected by the desktop.
func NewDesktopInspectClient(runtimeDir, sessionDir, clientStateDir string, uid uint32) *InspectClient {
	c := NewInspectClient(runtimeDir, sessionDir, clientStateDir, uid)
	config, err := ReadCollectorConfiguration(clientStateDir, uid)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !config.OnServer) {
		return c
	}
	c.remoteOnly = true
	if err != nil {
		return c
	}
	endpoint, grantDir, err := DesktopCollectorTarget(config, clientStateDir)
	if err != nil {
		return c
	}
	c.clientStateDir, c.desktopProfile = grantDir, config.SelectedCompany
	account, err := NewCollectorAccountClient(endpoint, c.clientStateDir, uid)
	if err == nil {
		c.transport = account.transport
	}
	return c
}

func (c *InspectClient) Close() {
	if relay := c.transport.relay; relay != nil {
		relay.close()
	}
}

func (c *InspectClient) UsesCollector() bool { return c.remoteOnly }
