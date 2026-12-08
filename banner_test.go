package banner

import (
	"bytes"
	"strings"
	"testing"
)

var info = Info{Name: "Sawang Face Recognition", Version: "v1.2.3", Commit: "3ea2845abcdef", BuildDate: "2026-12-08", GoVersion: "go1.27", OSArch: "linux/amd64", Port: "5000", Storage: "./storage", DashboardURL: "http://127.0.0.1:5000", HealthURL: "http://127.0.0.1:5000/api/v1/health"}

func TestPrintWideTTY(t *testing.T) {
	var buf bytes.Buffer
	printed, err := Print(&buf, info, Options{TTY: true, Width: 120})
	if err != nil || !printed {
		t.Fatalf("printed=%v err=%v", printed, err)
	}
	out := buf.String()
	for _, want := range []string{"Sawang Face Recognition", "v1.2.3", "3ea2845", "go1.27", "linux/amd64", "storage ./storage"} {
		if !strings.Contains(out, want) {
			t.Errorf("banner kehilangan %q", want)
		}
	}
}

func TestSkipNonTTYOrNarrow(t *testing.T) {
	for _, opts := range []Options{{TTY: false, Width: 120}, {TTY: true, Width: 80}} {
		var buf bytes.Buffer
		printed, err := Print(&buf, info, opts)
		if err != nil || printed || buf.Len() != 0 {
			t.Fatalf("opts=%+v printed=%v len=%d err=%v", opts, printed, buf.Len(), err)
		}
	}
}

func TestColorOptIn(t *testing.T) {
	var buf bytes.Buffer
	if _, err := Print(&buf, info, Options{TTY: true, Width: 120, Color: true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "\x1b[36m") {
		t.Fatal("warna tidak aktif")
	}
}
