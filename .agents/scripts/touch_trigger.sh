#!/usr/bin/env bash
# Ubah konstanta di internal/devtrigger/trigger.go supaya air restart backend.
set -euo pipefail
cd "$(dirname "$0")/../.."
stamp="generated-$(date -u +%Y%m%dT%H%M%SZ)"
perl -0pi -e "s/const Stamp = \"[^\"]*\"/const Stamp = \"${stamp}\"/" internal/devtrigger/trigger.go
echo "trigger: ${stamp}"
