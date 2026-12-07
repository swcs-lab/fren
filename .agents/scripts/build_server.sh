#!/usr/bin/env bash
# Dipanggil oleh .air.toml (jangan ubah config-nya).
set -euo pipefail
cd "$(dirname "$0")/../.."

# Entry point mengikuti struktur repo: pakai cmd/sawangfr kalau sudah ada.
if [ -d ./cmd/sawangfr ]; then
	go build -o ./tmp/main ./cmd/sawangfr
else
	go build -o ./tmp/main .
fi
