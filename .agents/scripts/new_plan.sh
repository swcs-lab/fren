#!/usr/bin/env bash
# Isi PLAN.md dengan kerangka diskusi baru (format wajib AGENTS.md).
# Menolak kalau PLAN masih berisi rencana aktif.
set -euo pipefail
cd "$(dirname "$0")/../.."

plan="PLAN.md"

if [ -s "$plan" ] && grep -qE '^## [0-9]+\.' "$plan"; then
	echo "PLAN.md masih berisi rencana aktif; arsipkan dulu (.agents/scripts/archive_plan.sh)." >&2
	exit 1
fi

if [ $# -lt 1 ] || [ -z "${1// }" ]; then
	echo "Pakai: .agents/scripts/new_plan.sh \"<topik>\"" >&2
	exit 1
fi

topic="$1"

{
	printf '# PLAN — %s\n\n' "$topic"
	cat <<'TPL'
Dokumen kerja (draft diskusi). Keadaan repo sebelum rencana sebelumnya ada di `WALKTHROUGHS.md` (satu entri) — baca dulu sebelum menyusun rencana baru.

## 1. Konteks
- Kondisi sekarang: ...
- Masalah: ...

## 2. Tujuan
- ...

## 3. Perubahan (rencana teknis)
- ...

<!-- Kalau menyentuh skema database: tulis query SQL dulu, lalu diagram Mermaid di bawahnya.
     Contoh:
```sql
CREATE TABLE contoh (id TEXT PRIMARY KEY);
```

**ERD setelah perubahan:**

```mermaid
erDiagram
    persons ||--o{ contoh : "relasi"
    contoh {
        TEXT id PK
    }
```
-->

## 4. Fase
- [ ] F1 — ...
- [ ] F2 — ...

**Alur fase:**

```mermaid
flowchart TD
    F1["F1 — ..."] --> F2["F2 — ..."]

    classDef todo fill:#eef7ff,stroke:#2f6bff,color:#14314b
    class F1,F2 todo
```

## 5. Risiko
- ...

## 6. Pertanyaan terbuka
1. … — Usul: **…** — <alasan>; alasan: <alasan teknis/produk>.
TPL
} >"$plan"

echo "PLAN.md diisi kerangka baru: $topic"
