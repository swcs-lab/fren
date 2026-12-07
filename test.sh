#!/usr/bin/env bash
# Test mode: cocokkan uji/ ke vektor di storage/.
set -euo pipefail
cd "$(dirname "$0")"
go run ./cmd/sawangfr test uji
