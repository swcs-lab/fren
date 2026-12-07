#!/usr/bin/env bash
# Arsipkan PLAN.md yang sudah 100% dieksekusi ke WALKTHROUGHS.md (append-only),
# lalu reset PLAN.md ke template kosong.
#
# WALKTHROUGHS.md HANYA boleh ditulis lewat script ini (CRITICAL, append-only).
set -euo pipefail
cd "$(dirname "$0")/../.."

plan="PLAN.md"
log="WALKTHROUGHS.md"

if [ ! -s "$plan" ]; then
	echo "PLAN.md kosong / tidak ada; tidak ada yang diarsipkan." >&2
	exit 1
fi

if grep -q "PLAN — <isi topik>" "$plan"; then
	echo "PLAN.md masih template kosong; isi dulu." >&2
	exit 1
fi

if grep -qE '^[[:space:]]*- \[ \]' "$plan"; then
	echo "PLAN.md masih punya checklist '- [ ]'. Selesaikan dulu (Loop Engineering 100%)." >&2
	exit 1
fi

title=$(head -n 1 "$plan" | sed 's/^# *//')
stamp=$(date -u +"%Y-%m-%dT%H:%M:%SZ")

if [ ! -f "$log" ]; then
	{
		echo "# WALKTHROUGHS"
		echo
		echo "Arsip append-only dari PLAN.md yang sudah dieksekusi."
		echo "DILARANG diedit manual atau oleh AI. Hanya \`.agents/scripts/archive_plan.sh\` yang menulis file ini."
	} >"$log"
fi

{
	printf '\n---\n\n## %s — %s\n\n' "$stamp" "$title"
	cat "$plan"
	printf '\n'
} >>"$log"

cat >"$plan" <<'TPL'
# PLAN — <isi topik>

Dokumen kerja (draft diskusi). Riwayat pekerjaan sebelumnya ada di `WALKTHROUGHS.md` (append-only) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- ...

## 2. Tujuan
- ...

## 3. Perubahan
- ...

## 4. Fase
- [ ] ...

## 5. Risiko
- ...

## 6. Pertanyaan terbuka
- ...
TPL

echo "PLAN.md diarsipkan ke $log (append-only); PLAN.md direset ke template."
