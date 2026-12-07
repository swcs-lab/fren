# Rule: runtime backend

1. **JANGAN** menjalankan backend di background (`&`, `nohup`, `setsid`, `go run . &`).
   Backend dev dijalankan lewat `air` (`make dev`), satu proses, foreground.
2. Untuk memaksa restart setelah mengubah template/CSS/JS hasil build, jalankan
   `make trigger` (`.agents/scripts/touch_trigger.sh`). Jangan kill/start manual.
3. E2E boleh menyalakan server sendiri karena Playwright mengelola lifecycle-nya
   (`webServer` → `e2e/start.sh`), bukan proses background manual.
4. `.air.toml` sudah disesuaikan dengan project; ubah hanya kalau struktur folder berubah.
