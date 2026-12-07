#!/usr/bin/env bash
# E2E: mulai dari storage kosong, lalu jalankan server.
set -euo pipefail
cd "$(dirname "$0")/.."
rm -rf storage
[ -x bin/sawangfr ] || make build
PORT=5051 JWT_SECRET=e2e-secret APP_ENV=development API_KEY=e2e-bootstrap-key exec ./bin/sawangfr
