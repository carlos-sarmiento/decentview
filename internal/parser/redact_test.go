package parser

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedactPayloadTcl(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "20240202T063530.shot"))
	if err != nil {
		t.Fatal(err)
	}
	red := RedactPayload(raw)
	for _, secret := range []string{"mattdbower@gmail.com", "a685c2c48a288c72f702c11f8ee052d5", "D8:B1:54:C8:CF:26", "FF:22:07:21:A0:60", "my_name Matt", "drinker_name Matt"} {
		if bytes.Contains(red, []byte(secret)) {
			t.Errorf("redacted payload still contains %q", secret)
		}
	}
	for _, kept := range []string{"\tdecent_login_email {}", "\tmy_name {}", "\tbluetooth_address {}"} {
		if !bytes.Contains(red, []byte(kept)) {
			t.Errorf("redacted payload lacks %q", kept)
		}
	}
	if !bytes.Equal(RedactPayload(red), red) {
		t.Error("redaction is not idempotent")
	}
	// The shot itself must survive redaction unchanged.
	orig, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(red)
	if err != nil {
		t.Fatalf("redacted payload no longer parses: %v", err)
	}
	if len(got.Series.Elapsed) != len(orig.Series.Elapsed) || got.ProfileTitle != orig.ProfileTitle || !got.Clock.Equal(orig.Clock) {
		t.Errorf("redaction changed the shot: %q/%v vs %q/%v", got.ProfileTitle, got.Clock, orig.ProfileTitle, orig.Clock)
	}
	if bytes.Count(red, []byte("\n")) != bytes.Count(raw, []byte("\n")) {
		t.Error("single-line values should keep the line count")
	}
}

func TestRedactPayloadJSON(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "20211019T100744.json"))
	if err != nil {
		t.Fatal(err)
	}
	red := RedactPayload(raw)
	for _, secret := range []string{"Miha Rekar", "FF:57:A4:60:B4:88", "00:1C:97:15:64:F6", "ACAIAL164F6"} {
		if bytes.Contains(red, []byte(secret)) {
			t.Errorf("redacted payload still contains %q", secret)
		}
	}
	orig, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(red)
	if err != nil {
		t.Fatalf("redacted JSON no longer parses: %v", err)
	}
	if len(got.Series.Elapsed) != len(orig.Series.Elapsed) || got.ProfileTitle != orig.ProfileTitle || got.Meta.BeanBrand != orig.Meta.BeanBrand {
		t.Error("redaction changed the shot")
	}
	if !bytes.Equal(RedactPayload(red), red) {
		t.Error("redaction is not idempotent")
	}
}

func TestRedactPayloadMultilineAndNumbers(t *testing.T) {
	tcl := "settings {\r\n\tdecent_login_password {line one\r\nline two}\r\n\tbean_brand {Acme}\r\n\tscale_period_AA:BB:CC:DD:EE:FF 0.1\r\n}\r\n"
	js := ` {"machine": {"serial_number": 12345, "visualizer_password": "p\"w", "bean": "keep <&>", "nested": {"my_name": "Ann"}}}`
	out := string(RedactPayload([]byte(tcl))) + string(RedactPayload([]byte(js)))
	for _, gone := range []string{"line one", "line two", "12345", `p\"w`, "Ann", "AA:BB:CC:DD:EE:FF"} {
		if strings.Contains(out, gone) {
			t.Errorf("%q survived redaction:\n%s", gone, out)
		}
	}
	for _, kept := range []string{"\tdecent_login_password {}\r\n\tbean_brand {Acme}\r\n", `"serial_number":""`, `"bean":"keep <&>"`, "scale_period_00:00:00:00:00:00 0.1"} {
		if !strings.Contains(out, kept) {
			t.Errorf("missing %q in:\n%s", kept, out)
		}
	}
}
