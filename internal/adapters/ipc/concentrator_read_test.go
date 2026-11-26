package ipc

import (
	"context"
	"encoding/json"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"infradesktop/internal/adapters/routerssh/deviceparse"
	"infradesktop/internal/modules/equipment"
	"infradesktop/internal/modules/foundation"
	"infradesktop/internal/testsupport/sshfixture"
	"infradesktop/internal/testsupport/testwait"
)

func TestConcentratorRadiusOnDemandHasNoSecretOrPermanentReceipt(t *testing.T) {
	commands := deviceparse.ConcInventoryCommands()
	replies := map[string]string{
		commands["version"]:       "6.49.13 (stable)\n",
		commands["aaa"]:           "use-radius: yes\naccounting: yes\ninterim-update: 5m\n",
		commands["radius-list"]:   "0 address=192.0.2.7 secret=discard-this-token timeout=300ms\n",
		commands["radius-status"]: "server-number=0\nrequests: 2\nrejects: 0\n",
		commands["radius-in"]:     "accept: yes\nport: 3799\n",
	}
	j := newPPJourney(t, sshfixture.Config{Family: "v6", Command: func(command string) (string, bool) {
		text, ok := replies[command]
		return text, ok
	}})
	setConcentratorTestRole(t, j)
	before, code := j.store.ReadEquipment(context.Background(), j.client.profile)
	if code != equipment.OK {
		t.Fatal(code)
	}
	started := j.peer.Commands.Load()
	result := readConcScope(t, j, equipment.ConcRadius)
	if len(result.Rows) != 4 || result.Cost.Commands != 5 || j.peer.Commands.Load() != started+5 {
		t.Fatalf("the single RADIUS request read a different command set: %d rows %d commands", len(result.Rows), result.Cost.Commands)
	}
	body, err := json.Marshal(result)
	if err != nil || strings.Contains(string(body), "secret") || strings.Contains(string(body), "discard-this-token") ||
		!strings.Contains(string(body), "192.0.2.7") || !strings.Contains(string(body), "3799") {
		t.Fatal("radius result lost public fields or exposed a secret")
	}
	after, code := j.store.ReadEquipment(context.Background(), j.client.profile)
	if code != equipment.OK || len(before.Operations) != len(after.Operations) {
		t.Fatal("direct read created a permanent operation")
	}
	j.call("pppoe.current", equipment.PPInput{DeviceID: j.device}, foundation.OK)
	if j.peer.Commands.Load() != started+5 {
		t.Fatal("reading stored PPP state made a network call")
	}
}

func setConcentratorTestRole(t *testing.T, j *ppJourney) {
	t.Helper()
	if code := j.store.UpdateEquipment(context.Background(), j.client.profile, func(state *equipment.State) equipment.Code {
		for i := range state.Devices {
			if state.Devices[i].ID == j.device {
				state.Devices[i].Role = equipment.RoleConcentrator
			}
		}
		return equipment.OK
	}); code != equipment.OK {
		t.Fatal(code)
	}
}

func readConcScope(t *testing.T, j *ppJourney, scope string) *equipment.PPReadResult {
	t.Helper()
	input := equipment.PPInput{DeviceID: j.device, Revision: 2, Operation: uuid.NewString(), Scope: scope}
	job := j.call("pppoe.read-start", input, foundation.OK).Data.PPPoE.Job
	for deadline := testwait.Limit(t); time.Now().Before(deadline); {
		status := j.call("pppoe.read-status", equipment.PPInput{JobID: job.ID}, foundation.OK).Data.PPPoE
		if status.Job.State == "RUNNING" {
			time.Sleep(time.Millisecond)
			continue
		}
		if status.Job.State != "SUCCEEDED" || status.Read == nil || status.Read.Scope != scope {
			t.Fatalf("read %s did not complete: %+v", scope, status.Job)
		}
		return status.Read
	}
	t.Fatalf("read %s timed out", scope)
	return nil
}

func TestConcentratorLiveReadsDoNotFetchConfiguration(t *testing.T) {
	commands := deviceparse.ConcInventoryCommands()
	replies := map[string]string{
		commands["radius-live"]:  "server-id=*A\nrequests: 2\n",
		commands["active-users"]: "0 name=technician via=ssh\n",
	}
	j := newPPJourney(t, sshfixture.Config{Family: "v6", Command: func(command string) (string, bool) {
		text, ok := replies[command]
		return text, ok
	}})
	setConcentratorTestRole(t, j)
	for _, read := range []struct{ scope, kind string }{
		{equipment.ConcRadiusLive, "radius-counter"},
		{equipment.ConcUsersLive, "active-users"},
	} {
		before := j.peer.Commands.Load()
		result := readConcScope(t, j, read.scope)
		if result.Cost.Commands != 1 || len(result.Rows) != 1 || result.Rows[0].Kind != read.kind ||
			j.peer.Commands.Load() != before+1 {
			t.Fatalf("%s must fetch only %s", read.scope, read.kind)
		}
	}
}

func TestConcentratorSummaryReadsOnlyCardFieldsInOneSSHCall(t *testing.T) {
	for _, version := range []string{"v6", "v7"} {
		t.Run(version, func(t *testing.T) {
			voltage := "=25.6"
			if version == "v6" {
				voltage = "~256"
			}
			response := "R\tcpu-load\t=7\nR\tfree-memory\t=963000000\nR\ttotal-memory\t=1073741824\n" +
				"R\ttemperature\t=37\nR\tvoltage\t" + voltage + "\n"
			command := make(chan string, 1)
			j := newPPJourney(t, sshfixture.Config{Family: version, Command: func(text string) (string, bool) {
				switch text {
				case "/system health print":
					return "temperature: 37C\nvoltage: 25.6V", true
				case "/system health print detail without-paging":
					return "0 name=temperature value=37 type=C\n1 name=voltage value=25.6 type=V", true
				}
				if !strings.Contains(text, `R\tcpu-load\t`) {
					return "", false
				}
				command <- text
				return response, true
			}})
			setConcentratorTestRole(t, j)
			before := j.peer.Commands.Load()
			result := readConcScope(t, j, equipment.ConcSummary)
			if result.Cost.Commands != 1 || j.peer.Commands.Load() != before+1 {
				t.Fatalf("expected a single SSH call, got %d", result.Cost.Commands)
			}
			select {
			case query := <-command:
				assertConcentratorSummaryCommand(t, query)
			default:
				t.Fatal("resource query missing")
			}
			assertConcentratorSummaryCard(t, result.Rows)
		})
	}
}

func assertConcentratorSummaryCommand(t *testing.T, command string) {
	t.Helper()
	gets := regexp.MustCompile(`get [a-z-]+`).FindAllString(command, -1)
	want := []string{"get cpu-load", "get free-memory", "get total-memory", "get temperature", "get voltage"}
	if !reflect.DeepEqual(gets, want) || strings.Contains(command, " print") ||
		strings.Count(command, " get ") != 8 || !strings.Contains(command, `name=\"temperature\"`) ||
		!strings.Contains(command, `name=\"voltage\"`) {
		t.Fatalf("unexpected RouterOS query: %s", command)
	}
}

func assertConcentratorSummaryCard(t *testing.T, rows []equipment.PPReadRow) {
	t.Helper()
	if len(rows) != 3 {
		t.Fatalf("expected resources and two sensors, got %d rows", len(rows))
	}
	fields := rows[0].Conc.Fields
	if rows[0].Kind != "summary" || fields["cpu"] != "7" || fields["free-memory"] != "963000000" ||
		fields["total-memory"] != "1073741824" {
		t.Fatalf("resource card lost CPU or memory: %v", fields)
	}
	for i, want := range []map[string]string{
		{"name": "temperature", "value": "37"},
		{"name": "voltage", "value": "25.6"},
	} {
		if row := rows[i+1]; row.Kind != "health-v7" || !reflect.DeepEqual(row.Conc.Fields, want) {
			t.Fatalf("sensor card changed: %+v", row.Conc)
		}
	}
}
