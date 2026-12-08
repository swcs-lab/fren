package main

import (
	"testing"
	"time"
)

func TestNextRunAt(t *testing.T) {
	loc := time.Local
	now := time.Date(2026, 12, 8, 3, 30, 0, 0, loc)
	want := time.Date(2026, 12, 8, 4, 0, 0, 0, loc)
	if got := nextRunAt(now, 4); !got.Equal(want) {
		t.Fatalf("nextRunAt 03:30 = %v, want %v", got, want)
	}
	now = time.Date(2026, 12, 8, 5, 0, 0, 0, loc)
	want = time.Date(2026, 12, 9, 4, 0, 0, 0, loc)
	if got := nextRunAt(now, 4); !got.Equal(want) {
		t.Fatalf("nextRunAt 05:00 = %v, want %v", got, want)
	}
}
