package main

import (
	"context"
	"os"
	"strconv"
	"time"

	"sawang-face-recognition/internal/store"
)

// nextRunAt mengembalikan waktu berikutnya pada jam tertentu (lokal server).
func nextRunAt(now time.Time, hour int) time.Time {
	next := time.Date(now.Year(), now.Month(), now.Day(), hour, 0, 0, 0, now.Location())
	if !next.After(now) {
		next = next.Add(24 * time.Hour)
	}
	return next
}

// startScheduler menjalankan retensi log + review sekali saat boot lalu tiap 04:00.
func startScheduler(ctx context.Context, st *store.Store, photosDir string, logRetentionDays int) {
	run := func() {
		if err := st.PurgeOldLogs(logRetentionDays); err != nil {
			return
		}
		paths, err := st.PruneReviews(14 * 24 * time.Hour)
		if err != nil {
			return
		}
		for _, path := range paths {
			_ = os.Remove(path)
		}
	}
	run()
	for {
		timer := time.NewTimer(time.Until(nextRunAt(time.Now(), 4)))
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			run()
		}
	}
}

func retentionDays(st *store.Store) int {
	n, err := strconv.Atoi(st.GetSetting("log_retention_days", "30"))
	if err != nil || n < 1 || n > 365 {
		return 30
	}
	return n
}
