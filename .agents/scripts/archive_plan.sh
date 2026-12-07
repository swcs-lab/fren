#!/usr/bin/env bash
# Arsipkan PLAN.md yang sudah 100% dieksekusi ke WALKTHROUGHS.md (append-only),
# sekaligus menyelaraskan entri lama dengan PLAN yang dianggap BENAR,
# lalu reset PLAN.md ke template kosong.
#
# WALKTHROUGHS.md HANYA boleh ditulis lewat script ini (CRITICAL, append-only).
# Koreksi entri lama WAJIB dideklarasikan di `## 7. Perubahan WALKTHROUGHS`.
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

# --- Bagian 7 wajib ada dan sudah diisi -------------------------------------
section8=$(awk '/^## 7\. Perubahan WALKTHROUGHS/{flag=1; next} /^## /{flag=0} flag' "$plan")
if [ -z "${section8//[$' \t\n']/}" ]; then
	echo "PLAN.md belum punya '## 7. Perubahan WALKTHROUGHS' atau isinya kosong." >&2
	echo "Isi minimal satu baris koreksi, atau tulis '- Tidak ada perubahan.'" >&2
	exit 1
fi
if printf '%s\n' "$section8" | grep -qE '^[[:space:]]*- \.\.\.'; then
	echo "'## 7. Perubahan WALKTHROUGHS' masih template ('- ...'); isi dulu." >&2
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

# --- Selaraskan entri lama sesuai bagian 7 (minimal, tidak menghapus entri) --
plan="$plan" log="$log" stamp="$stamp" python3 - <<'PY'
import os, re, sys

plan_path = os.environ["plan"]
log_path = os.environ["log"]
stamp = os.environ["stamp"]

plan = open(plan_path, encoding="utf-8").read()
m = re.search(r"^## 7\. Perubahan WALKTHROUGHS\s*$(.*?)(?=^## |\Z)", plan, re.M | re.S)
if not m:
    sys.exit("bagian 7 tidak ditemukan")
body = m.group(1)

corrections = []
for line in body.splitlines():
    line = line.strip()
    if not line.startswith("- "):
        continue
    item = line[2:].strip()
    if item.lower().startswith("tidak ada perubahan"):
        continue
    # PLAN boleh meng-escape tanda kutip (\"); normalisasi supaya cocok dengan teks asli.
    item = item.replace('\\"', '"')
    mm = re.match(r'\[(?P<entry>[^\]]+)\]\s*(?P<rest>.+)$', item)
    if not mm:
        sys.exit(f"format koreksi tidak dikenal: {item!r}\n"
                 'pakai: - [judul entri] ganti "lama" → "baru"')
    corrections.append((mm.group("entry").strip(), mm.group("rest").strip()))

if not corrections:
    print("Tidak ada koreksi entri lama (bagian 7 menyatakan tidak ada perubahan).")
    sys.exit(0)

log = open(log_path, encoding="utf-8").read()

for entry, rest in corrections:
    rules = []
    # Aturan dipisah "; " HANYA bila berada di luar tanda kutip.
    parts, buf, inq = [], "", False
    i = 0
    while i < len(rest):
        ch = rest[i]
        if ch == '"':
            inq = not inq
        if not inq and rest.startswith("; ", i):
            parts.append(buf)
            buf = ""
            i += 2
            continue
        buf += ch
        i += 1
    if buf.strip():
        parts.append(buf)
    for rule in [p.strip() for p in parts if p.strip()]:
        gm = re.match(r'ganti\s+"(?P<old>.+?)"\s*(?:→|->)\s*"(?P<new>.*)"$', rule)
        tm = re.match(r'tandai\s+"(?P<what>.+?)"\s+sebagai\s+dihapus$', rule, re.I)
        if gm:
            rules.append(("ganti", gm.group("old"), gm.group("new")))
        elif tm:
            rules.append(("hapus", tm.group("what"), f"~~{tm.group('what')}~~ (dihapus)"))
        else:
            sys.exit(f"aturan koreksi tidak dikenal untuk [{entry}]: {rule!r}")

    # cari entri berdasarkan judul (## <stamp> — <judul>)
    heads = [h for h in re.finditer(r"^## .*?—\s*(?P<title>.+)$", log, re.M)
             if entry.lower() in h.group("title").lower()]
    if not heads:
        sys.exit(f"entri WALKTHROUGHS tidak ditemukan untuk [{entry}]")
    if len(heads) > 1:
        sys.exit(f"[{entry}] cocok dengan lebih dari satu entri; perjelas judulnya")

    # Batas entri: heading "## <stamp> — ..." berikutnya (bukan "## 2. Tujuan" di dalam entri).
    start = heads[0].start()
    following = [h.start() for h in re.finditer(r"^## \S+ — ", log[heads[0].end():], re.M)]
    end = heads[0].end() + following[0] if following else len(log)
    chunk = log[start:end]
    applied = []

    for kind, old, new in rules:
        if kind == "ganti":
            if old not in chunk:
                sys.exit(f"[{entry}] teks tidak ditemukan: {old!r}")
            chunk = chunk.replace(old, new, 1)
            applied.append(f'ganti "{old}" → "{new}"')
        else:
            if old not in chunk:
                sys.exit(f"[{entry}] teks tidak ditemukan: {old!r}")
            chunk = re.sub(re.escape(old), new, chunk, count=1)
            applied.append(f'tandai "{old}" dihapus')

    note = f"\n> Diperbarui {stamp} (diselaraskan dengan PLAN terbaru): " + "; ".join(applied) + "\n"
    chunk = chunk.rstrip() + note + "\n"
    log = log[:start] + chunk + log[end:]

open(log_path, "w", encoding="utf-8").write(log)
print(f"{len(corrections)} entri lama diselaraskan: " + ", ".join(e for e, _ in corrections))
PY

# --- Append PLAN (sumber kebenaran) ----------------------------------------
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
- Tidak ada.

## 7. Perubahan WALKTHROUGHS
- ...
TPL

echo "PLAN.md diarsipkan ke $log (append-only); PLAN.md direset ke template."
