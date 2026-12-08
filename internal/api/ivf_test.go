package api

import (
	"bytes"
	"encoding/binary"
	"testing"
)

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
	if got := binary.LittleEndian.Uint32(raw[16:20]); got != 1 {
		t.Fatalf("timebase denom = %d, want 1", got)
	}
	if got := binary.LittleEndian.Uint32(raw[20:24]); got != 5 {
		t.Fatalf("timebase num = %d, want 5", got)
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
	if got := binary.LittleEndian.Uint64(raw[44+3+4:]); got != 200_000 {
		t.Fatalf("timestamp frame 1 = %d, want 200000", got)
	}
	if w.frames != 2 {
		t.Fatalf("frames = %d, want 2", w.frames)
	}
}
