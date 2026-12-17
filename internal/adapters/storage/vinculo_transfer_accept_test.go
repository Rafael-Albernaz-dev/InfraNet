package storage

import (
	"context"
	"testing"

	"infradesktop/internal/modules/equipment"
)

// Aceite L-QA2-VINCULO (Claude, 17/12/2026). Decisão do usuário em 17/12: o IP da sessão PPPoE é dinâmico;
// a CPE cadastrada num IP que o login antigo deixou passa para o login atual quando AP e caller-id provam,
// sem perguntar, e a troca vira o evento CPE_TRANSFERRED (Before = login antigo, After = login novo).
// Real: 7 CPEs ocupavam IP de outro login e bloqueavam o vínculo (QA 0.7.19 R2, passo 5).

const aceiteKindCPETransferred = "CPE_TRANSFERRED"

func aceiteBindRow(t *testing.T, f *enlaceFixture, row equipment.PPRow, d *equipment.Device) equipment.Code {
	t.Helper()
	effect := savedCPEBindFixtureForRow(t, f, row)
	if d != nil {
		effect.Device = *d
		effect.Link.CPE = d.ID
	}
	effect.Device.Fingerprint = "SHA256:synthetic-fingerprint"
	effect.Reading = &equipment.RadioReading{WirelessMAC: row.Caller}
	return f.j.st.SaveVerifiedCPEBind(context.Background(), companyX, effect)
}

func aceiteCPEAt(t *testing.T, f *enlaceFixture, address string) equipment.Device {
	t.Helper()
	var found []equipment.Device
	for _, d := range f.devices(t) {
		if d.Role == equipment.RoleCPE && d.Address == address {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want exactly one CPE at %s, got %d", address, len(found))
	}
	return found[0]
}

func aceiteLinkedCPE(t *testing.T, f *enlaceFixture, login string) string {
	t.Helper()
	links, code := f.j.st.RadioLinks(context.Background(), companyX, f.target.Device.ID, login)
	if code != equipment.OK {
		t.Fatal(code)
	}
	for _, l := range links {
		if l.Scope == equipment.PPScope {
			return l.CPE
		}
	}
	return ""
}

// O login A deixou o IP; o login B está nele agora. A CPE gravada para A passa para B.
func TestAceiteVinculoTransfersCPEFromLoginThatLeftTheIP(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 2)
	a, b := f.observation.Rows[0], f.observation.Rows[1]
	if code := aceiteBindRow(t, f, a, nil); code != equipment.OK {
		t.Fatal("fixture bind A", code)
	}
	cpe := aceiteCPEAt(t, f, a.Address)
	ip := a.Address
	a.Address, b.Address = "100.64.9.9", ip
	f.publish(t, []equipment.PPRow{a, b})
	b = f.observation.Rows[1]
	if code := aceiteBindRow(t, f, b, &cpe); code != equipment.OK {
		t.Fatal("bind B on the IP that A left must transfer the CPE", code)
	}
	after := aceiteCPEAt(t, f, ip)
	if after.ID != cpe.ID || after.CPELogin == nil || after.CPELogin.Login != b.Login {
		t.Fatalf("CPE must now belong to %s, got %+v", b.Login, after.CPELogin)
	}
	if got := aceiteLinkedCPE(t, f, b.Login); got != cpe.ID {
		t.Fatalf("login B must be linked to the CPE, got %q", got)
	}
	if got := aceiteLinkedCPE(t, f, a.Login); got == cpe.ID {
		t.Fatal("login A must no longer point to the transferred CPE")
	}
	events, total, code := f.j.st.ListEvents(context.Background(), companyX,
		equipment.EventQuery{DeviceID: cpe.ID, Kind: aceiteKindCPETransferred})
	if code != equipment.OK || total != 1 || len(events) != 1 {
		t.Fatalf("want one %s event, code=%s total=%d", aceiteKindCPETransferred, code, total)
	}
	if events[0].Before != a.Login || events[0].After != b.Login {
		t.Fatalf("event must say %s → %s, got %s → %s", a.Login, b.Login, events[0].Before, events[0].After)
	}
}

// Nunca: tirar a CPE de um login que continua ONLINE naquele IP.
func TestAceiteVinculoKeepsCPEWhileOldLoginStillOnTheIP(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 2)
	a, b := f.observation.Rows[0], f.observation.Rows[1]
	if code := aceiteBindRow(t, f, a, nil); code != equipment.OK {
		t.Fatal("fixture bind A", code)
	}
	cpe := aceiteCPEAt(t, f, a.Address)
	if code := aceiteBindRow(t, f, b, &cpe); code == equipment.OK {
		t.Fatal("CPE of a login still online on its IP must not move")
	}
	if after := aceiteCPEAt(t, f, a.Address); after.CPELogin == nil || after.CPELogin.Login != a.Login {
		t.Fatal("CPE owner changed although the bind was refused")
	}
	_, total, _ := f.j.st.ListEvents(context.Background(), companyX,
		equipment.EventQuery{DeviceID: cpe.ID, Kind: aceiteKindCPETransferred})
	if total != 0 {
		t.Fatal("refused bind must not record a transfer")
	}
}

// Antena trocada: o caller-id de A mudou e A está num IP novo. O vínculo novo de A substitui o velho.
func TestAceiteVinculoReplacesLinkWhenTheAntennaChanged(t *testing.T) {
	t.Parallel()
	f := newEnlaceFixture(t, 1)
	a := f.observation.Rows[0]
	if code := aceiteBindRow(t, f, a, nil); code != equipment.OK {
		t.Fatal("fixture bind A", code)
	}
	old := aceiteCPEAt(t, f, a.Address)
	a.Caller, a.Address = "02:00:00:00:0a:0a", "100.64.8.8"
	f.publish(t, []equipment.PPRow{a})
	a = f.observation.Rows[0]
	if code := aceiteBindRow(t, f, a, nil); code != equipment.OK {
		t.Fatal("new antenna of the same login must bind", code)
	}
	if got := aceiteLinkedCPE(t, f, a.Login); got == "" || got == old.ID {
		t.Fatalf("login must point to the new CPE, got %q (old %s)", got, old.ID)
	}
}
