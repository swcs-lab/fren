package store

import (
	"fmt"
	"testing"
)

func TestRecentActivityLastHour(t *testing.T) {
	st := openTest(t)
	alice, err := st.CreatePerson("alice", "", [][]byte{enc(t, 1)})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := st.CreatePerson("bob", "", [][]byte{enc(t, 2)})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		pid    string
		status string
	}{
		{alice, "MATCH"}, {alice, "MATCH"}, {bob, "MATCH"}, {alice, "UNKNOWN"},
	} {
		if err := st.InsertIdentifyLog(row.pid, "req", 0.3, row.status, "api"); err != nil {
			t.Fatal(err)
		}
	}
	act, err := st.RecentActivityLastHour(10)
	if err != nil {
		t.Fatal(err)
	}
	if len(act) != 2 || act[0].Name != "alice" || act[0].Count != 2 || act[1].Name != "bob" || act[1].Count != 1 {
		t.Fatalf("activity = %+v", act)
	}
}

func TestIdentifyLogAuditColumns(t *testing.T) {
	st := openTest(t)
	if err := st.InsertIdentifyLogEntry(IdentifyLog{
		APIKeyID: "", ReviewID: "", Distance: 0.4, Status: "UNKNOWN", Source: "api",
		RequestID: "req-1", Request: `{"a":1}`, Response: `{"b":2}`,
	}); err != nil {
		t.Fatal(err)
	}
	var req, resp, source string
	if err := st.db.QueryRow(`SELECT request, response, source FROM identify_logs`).Scan(&req, &resp, &source); err != nil {
		t.Fatal(err)
	}
	if req != `{"a":1}` || resp != `{"b":2}` || source != "api" {
		t.Fatalf("audit = %q %q %q", req, resp, source)
	}
}

func TestPurgeOldLogs(t *testing.T) {
	st := openTest(t)
	for _, days := range []int{31, 29} {
		if _, err := st.db.Exec(`INSERT INTO identify_logs(distance,status,source,created_at)
			VALUES(0.4,'UNKNOWN','api',datetime('now', ?))`, fmt.Sprintf("-%d days", days)); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.PurgeOldLogs(30); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := st.db.QueryRow(`SELECT count(*) FROM identify_logs`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("log tersisa = %d, mau 1", n)
	}
}
