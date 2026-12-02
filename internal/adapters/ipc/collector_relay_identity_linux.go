package ipc

import (
	"errors"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

const isolatedCollectorRuntime = "/run/infradesktop-collector-relay"

func collectorRelayListener(runtime string, daemonUID uint32) (string, uint32, os.FileMode, error) {
	if os.Getenv("INFRADESKTOP_RELAY_ISOLATED") != "1" {
		return runtime, daemonUID, 0600, nil
	}
	relayUID, err := collectorUnixUID("infranet-collector")
	if err != nil || relayUID == daemonUID {
		return "", 0, 0, errUnsafe
	}
	return isolatedCollectorRuntime, relayUID, 0660, nil
}

func collectorUnixUID(name string) (uint32, error) {
	account, err := user.Lookup(name)
	if err != nil {
		return 0, err
	}
	uid, err := strconv.ParseUint(account.Uid, 10, 32)
	if err != nil || uid == 0 {
		return 0, errUnsafe
	}
	return uint32(uid), nil
}

func validateRelaySocket(runtime string) error {
	uid := uint32(os.Getuid())
	path := filepath.Join(runtime, relaySocket)
	if runtime == isolatedCollectorRuntime {
		return validateIsolatedRelaySocket(path, uid)
	}
	if err := safeDir(runtime, uid); err != nil {
		return err
	}
	// ignored: the private socket must only pass file type and ownership validation.
	_, err := privateFile(path, uid, os.ModeSocket)
	return err
}

func validateIsolatedRelaySocket(path string, relayUID uint32) error {
	daemonUID, err := collectorUnixUID("infranet-collectord")
	if err != nil || daemonUID == relayUID {
		return errUnsafe
	}
	info, err := os.Lstat(path)
	if err != nil || info.Mode() != os.ModeSocket|0660 || !owned(info, daemonUID) {
		return errUnsafe
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	if !ok || owner.Gid != uint32(os.Getgid()) {
		return errUnsafe
	}
	return nil
}

func removeStaleRelaySocket(path string, uid uint32) error {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || info.Mode()&os.ModeSocket == 0 || !owned(info, uid) {
		return errUnsafe
	}
	conn, err := net.DialTimeout("unix", path, 250*time.Millisecond)
	if err == nil {
		conn.Close()
		return errUnsafe
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return err
	}
	return os.Remove(path)
}
