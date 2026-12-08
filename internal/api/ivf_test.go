package api

import (
	"bytes"
	"encoding/binary"
	"os/exec"
	"path/filepath"
	"testing"
)

// rootDir mengembalikan akar repo (dua level di atas package ini).
func rootDir(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestIVFWriter(t *testing.T) {
	var buf bytes.Buffer
	w := newIVFWriter(&buf, 640, 480, 5)

	// Frame pertama menulis header lalu frame header + payload.
	if err := w.writeFrame([]byte{0x10, 0x20, 0x30}); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	if len(raw) != 32+12+3 {
		t.Fatalf("panjang = %d, want 47", len(raw))
	}
	if string(raw[0:4]) != "DKIF" {
		t.Fatalf("signature = %q, want DKIF", raw[0:4])
	}
	if string(raw[8:12]) != "VP80" {
		t.Fatalf("codec = %q, want VP80", raw[8:12])
	}
	if got := binary.LittleEndian.Uint16(raw[12:14]); got != 640 {
		t.Fatalf("width = %d, want 640", got)
	}
	if got := binary.LittleEndian.Uint16(raw[14:16]); got != 480 {
		t.Fatalf("height = %d, want 480", got)
	}
	if got := binary.LittleEndian.Uint32(raw[16:20]); got != 5 {
		t.Fatalf("rate numerator = %d, want 5 (fps)", got)
	}
	if got := binary.LittleEndian.Uint32(raw[20:24]); got != 1 {
		t.Fatalf("rate denominator = %d, want 1", got)
	}
	if got := binary.LittleEndian.Uint32(raw[32:36]); got != 3 {
		t.Fatalf("frame size = %d, want 3", got)
	}
	if got := binary.LittleEndian.Uint64(raw[36:44]); got != 0 {
		t.Fatalf("timestamp frame 0 = %d, want 0", got)
	}
	if !bytes.Equal(raw[44:47], []byte{0x10, 0x20, 0x30}) {
		t.Fatalf("payload = %v", raw[44:47])
	}

	// Frame kedua: tanpa header file, timestamp naik 1/fps detik.
	if err := w.writeFrame([]byte{0xAA}); err != nil {
		t.Fatal(err)
	}
	raw = buf.Bytes()
	if len(raw) != 32+12+3+12+1 {
		t.Fatalf("panjang = %d, want 60", len(raw))
	}
	if got := binary.LittleEndian.Uint32(raw[44+3+0:]); got != 1 {
		t.Fatalf("frame size 2 = %d, want 1", got)
	}
	if got := binary.LittleEndian.Uint64(raw[44+3+4:]); got != 1 {
		t.Fatalf("timestamp frame 1 = %d, want 1", got)
	}
	if w.frames != 2 {
		t.Fatalf("frames = %d, want 2", w.frames)
	}
}

// TestIVFWriterDecodesWithFFmpeg memastikan stream IVF yang ditulis ivfWriter
// benar-benar bisa didekode ffmpeg dan menghasilkan frame RGB utuh.
// Dilewati kalau ffmpeg tidak terpasang.
func TestIVFWriterDecodesWithFFmpeg(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg tidak terpasang")
	}
	// Buat satu frame VP8 nyata dari gambar uji, lalu bungkus dengan ivfWriter.
	src := filepath.Join(rootDir(t), "uji", "raffi-ahmad-1.jpg")
	raw, err := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error", //nolint:gosec // argumen konstan, path fixture internal
		"-i", src, "-frames:v", "3", "-vf", "scale=320:240",
		"-c:v", "libvpx", "-f", "ivf", "-").Output()
	if err != nil {
		t.Skipf("ffmpeg encode: %v", err)
	}
	if len(raw) < 32 {
		t.Skip("encode kosong")
	}
	var frames [][]byte
	off := 32
	for off+12 <= len(raw) {
		size := int(binary.LittleEndian.Uint32(raw[off : off+4]))
		off += 12
		if off+size > len(raw) {
			break
		}
		frames = append(frames, raw[off:off+size])
		off += size
	}
	if len(frames) == 0 {
		t.Skip("tidak ada frame dari ffmpeg")
	}

	var buf bytes.Buffer
	w := newIVFWriter(&buf, 320, 240, 10)
	for _, f := range frames {
		if err := w.writeFrame(f); err != nil {
			t.Fatal(err)
		}
	}

	cmd := exec.Command("ffmpeg", "-hide_banner", "-loglevel", "error",
		"-f", "ivf", "-i", "pipe:0", "-f", "rawvideo", "-pix_fmt", "rgb24", "-an", "pipe:1")
	cmd.Stdin = bytes.NewReader(buf.Bytes())
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("ffmpeg decode: %v", err)
	}
	want := 320 * 240 * 3 * len(frames)
	if len(out) != want {
		t.Fatalf("output = %d byte, want %d (%d frame)", len(out), want, len(frames))
	}
}
