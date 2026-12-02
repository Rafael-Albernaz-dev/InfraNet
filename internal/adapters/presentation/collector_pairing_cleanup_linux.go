package presentation

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func removeExpiredPairingStages(root string, uid uint32, now time.Time) {
	sites, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, site := range sites {
		if site.IsDir() && collectorHexName(site.Name(), 16) {
			expireSitePairings(filepath.Join(root, site.Name()), uid, now)
		}
	}
}

func expireSitePairings(site string, uid uint32, now time.Time) {
	stages, err := os.ReadDir(site)
	if err != nil {
		return
	}
	for _, stage := range stages {
		if stage.IsDir() && knownPairingStage(stage.Name()) && pairingStageExpired(stage, uid, now) {
			// ignored: a transient cleanup failure must not block access to an enrolled site.
			_ = os.RemoveAll(filepath.Join(site, stage.Name()))
		}
	}
}

func pairingStageExpired(stage os.DirEntry, uid uint32, now time.Time) bool {
	info, err := stage.Info()
	if err != nil || info.Mode().Perm() != 0700 || now.Sub(info.ModTime()) < 24*time.Hour {
		return false
	}
	owner, ok := info.Sys().(*syscall.Stat_t)
	return ok && owner.Uid == uid
}

func knownPairingStage(name string) bool {
	if digest, ok := strings.CutPrefix(name, ".pairing-"); ok {
		return collectorHexName(digest, 32)
	}
	if suffix, ok := strings.CutPrefix(name, ".join-"); ok {
		// ignored: only the syntax of the previous temporary-directory naming matters.
		_, err := strconv.ParseUint(suffix, 10, 32)
		return err == nil
	}
	return false
}

func collectorHexName(value string, width int) bool {
	// ignored: the decoded bytes are not used when validating a directory name.
	_, err := hex.DecodeString(value)
	return len(value) == width && err == nil && strings.ToLower(value) == value
}
