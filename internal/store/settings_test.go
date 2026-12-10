package store

import (
	"testing"
)

func TestSettings(t *testing.T) {
	st := openTest(t)
	if err := st.SetSetting("match_threshold", "0.5"); err != nil {
		t.Fatal(err)
	}
	m, err := st.Settings()
	if err != nil || m["match_threshold"] != "0.5" {
		t.Fatalf("settings = %v, %v", m, err)
	}
}
