package radioparse

import (
	"infradesktop/internal/modules/equipment"
	"os"
	"strings"
	"testing"
)

func TestAnonymizeRadioGoldenMasksSecretsAndKeepsStructure(t *testing.T) {
	sample := strings.Join([]string{
		"L07-INTERFACES",
		` 0  R ;;; Comentário sensível do enlace`,
		`      name="wlan1" mac-address=AA:BB:CC:DD:EE:01 mode=ap-bridge ssid="ISP-Secreta"`,
		`      wds-ignore-ssid=no comment="Obs do AP" identity="Torre-Norte"`,
		"L07-CLIENTS",
		` 0 interface=wlan1 radio-name="Jo\C3\A3o Concei\C3\A7\C3\A3o" mac-address=AA:BB:CC:DD:EE:02 last-ip=10.20.30.40`,
		` 1 interface=wlan1 radio-name=Maria-CPE mac-address=aa:bb:cc:dd:ee:02 last-ip=""`,
		` 2 interface=wlan1 radio-name="Inv\FFalido" mac-address=AA:BB:CC:DD:EE:01 comment="Outro"`,
	}, "\n")

	got := AnonymizeRadioGolden(sample)
	for _, secret := range []string{
		"Comentário sensível", "ISP-Secreta", "Obs do AP", "Torre-Norte",
		"10.20.30.40", "Outro", "Maria-CPE", "Jo", "Concei", "Inv", "alido",
		"AA:BB:CC:DD:EE:01", "AA:BB:CC:DD:EE:02", "aa:bb:cc:dd:ee:02",
	} {
		if strings.Contains(got, secret) {
			t.Fatalf("secret %q leaked in anonymized output:\n%s", secret, got)
		}
	}
	if !strings.Contains(got, ";;; [omitido]") {
		t.Fatalf("expected ;;; line masked, got:\n%s", got)
	}
	if !strings.Contains(got, `wds-ignore-ssid=no`) {
		t.Fatalf("wds-ignore-ssid should remain untouched, got:\n%s", got)
	}
	if !strings.Contains(got, `radio-name="cliente01-\C3\A3\C3\A7\C3\A3"`) {
		t.Fatalf("expected \\XX escapes preserved, got:\n%s", got)
	}
	if !strings.Contains(got, `radio-name=cliente02`) || !strings.Contains(got, `radio-name="cliente03-\FF"`) {
		t.Fatalf("expected anonymized client names, got:\n%s", got)
	}
	if strings.Count(got, "02:00:00:00:00:01") != 2 || strings.Count(got, "02:00:00:00:00:02") != 2 {
		t.Fatalf("expected deterministic MAC mapping across case/occurrences, got:\n%s", got)
	}
	if strings.Count(got, "\n") != strings.Count(sample, "\n") {
		t.Fatalf("line count changed: got %d want %d", strings.Count(got, "\n"), strings.Count(sample, "\n"))
	}
}

func TestAnonymizeRadioGoldenOverExistingGoldens(t *testing.T) {
	cases := []struct {
		file      string
		secrets   []string
		parseFunc func(string) (*equipment.RadioReading, equipment.Code)
	}{
		{"l07_ap_v6_real.txt", []string{"LAB-AP03-SSID", "LAB-AP02-SSID", "CPE-I2", "02:00:00:00:10:06"}, ParseRadioAP},
		{"l07_ap_v6_wrap_real.txt", []string{"LAB-AP03-SSID", "LAB-AP02-SSID", "CPE-I2", "02:00:00:00:10:05"}, ParseRadioAP},
		{"l07_ap_v6_p02_real.txt", []string{"LAB-P02-SSID", `a\C3\A7\C3\A3o`, "02:00:00:00:20:01"}, ParseRadioAP},
		{"l07_avulso_station_v6.txt", []string{"LAB-SSID", "LAB-PEER", "02:00:00:00:20:02"}, ParseRadioStationV6},
		{"l07_airos_xm_real.txt", []string{"LAB-AP02-SSID", "CPE-U1", "02:00:00:00:10:01"}, ParseRadioAirOS},
		{"l07_airos_xw_6_3_6.txt", []string{"synthetic-ssid", "CPE synthetic XW", "02:BF:4F:90:19:C5"}, ParseRadioAirOS},
		{"l07_wom_iw_real.txt", []string{"LAB-AP02-SSID", "02:00:00:00:10:03"}, ParseRadioWOM},
	}
	for _, tc := range cases {
		t.Run(tc.file, func(t *testing.T) {
			raw, err := os.ReadFile("testdata/" + tc.file)
			if err != nil {
				t.Fatal(err)
			}
			anon := AnonymizeRadioGolden(string(raw))
			for _, secret := range tc.secrets {
				if strings.Contains(anon, secret) {
					t.Fatalf("%s leaked %q after anonymization", tc.file, secret)
				}
			}
			if _, code := tc.parseFunc(anon); code != equipment.OK {
				t.Fatalf("%s failed parser after anonymization: code=%s", tc.file, code)
			}
		})
	}
}
