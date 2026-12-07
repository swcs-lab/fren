#!/usr/bin/env bash
# Test mode: rebuild storage/ dari dataset/.
set -euo pipefail
cd "$(dirname "$0")"
rm -f storage/database/face.db
rm -rf storage/photos storage/models
mkdir -p storage/database storage/photos storage/models
go run ./cmd/sawangfr learn dataset
