package deviceparse

import (
	"testing"
	"time"

	"infradesktop/internal/modules/equipment"
)

func TestConcentratorResourceReportsFrequencyAndAllWebFigFields(t *testing.T) {
	commands := ConcCommandsForScope(equipment.ConcResources, "")
	if len(commands) != 1 || commands[0].Text != "/system resource print" {
		t.Fatalf("Resources must use the original top-level print only: %v", commands)
	}
	const raw = `uptime: 33w2d18h25m04s
version: 7.14.3 (stable)
build-time: Apr/19/2024 09:56:07
factory-software: 6.43.10
free-memory: 899.8MiB
total-memory: 1024.0MiB
cpu: ARM
cpu-count: 4
cpu-frequency: 533MHz
cpu-load: 7%
free-hdd-space: 400.0MiB
total-hdd-space: 512.0MiB
write-sect-since-reboot: 12
write-sect-total: 735
bad-blocks: 0%
architecture-name: arm
board-name: RB4011iGS+
platform: MikroTik`
	rows, code := ParseConcentratorOutput("resources", raw, time.Time{})
	if code != equipment.OK || len(rows) != 1 || len(rows[0].Conc.Fields) != 17 {
		t.Fatalf("unexpected resource fields: %s %+v", code, rows)
	}
	fields := rows[0].Conc.Fields
	if fields["cpu-frequency"] != "533MHz" || fields["write-sect-total"] != "735" ||
		fields["factory-software"] != "6.43.10" {
		t.Fatalf("resource output changed allowed values: %v", fields)
	}
}

func TestConcentratorUserProjectionKeepsCommentAndNeverCopiesPassword(t *testing.T) {
	const raw = `Flags: X - disabled
 0 X ;;; Maintenance
     name=operator group=read address=192.0.2.0/24 password="discard-canary" last-logged-in=2026-11-26
 1 name=viewer group=read address="" comment="Read only"`
	rows, code := ParseConcentratorOutput("users", raw, time.Time{})
	if code != equipment.OK || len(rows) != 2 {
		t.Fatalf("unexpected users: %s %d", code, len(rows))
	}
	first, second := rows[0].Conc.Fields, rows[1].Conc.Fields
	if first["comment"] != "Maintenance" || first["disabled"] != "yes" ||
		first["address"] != "192.0.2.0/24" || second["comment"] != "Read only" || first["password"] != "" {
		t.Fatalf("unexpected safe user fields: %v %v", first, second)
	}
}
