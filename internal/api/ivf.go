package api

import (
	"encoding/binary"
	"io"
)

// ivfWriter membungkus frame VP8 menjadi stream IVF supaya bisa didekode ffmpeg
// (`ffmpeg -f ivf -i -`). ffmpeg tidak punya demuxer raw VP8, jadi header IVF
// wajib ditulis sendiri.
//
// Layout: header 32 byte (signature "DKIF", version, header length, codec
// "VP80", width, height, timebase denominator/numerator, frame count) lalu per
// frame 12 byte (ukuran data, timestamp) diikuti payload.
type ivfWriter struct {
	w        io.Writer
	width    uint16
	height   uint16
	frames   uint32
	timebase uint32 // denominator timebase; 1/fps
	header   bool
}

func newIVFWriter(w io.Writer, width, height, fps int) *ivfWriter {
	if fps <= 0 {
		fps = 1
	}
	// Resolusi dibatasi daftar streamResolutions (maks 1280x720) dan fps ≤ 30,
	// jadi konversi di bawah ini selalu masuk rentang tipe.
	return &ivfWriter{
		w:        w,
		width:    uint16(clampInt(width, 0, 65535)),  //nolint:gosec // dibatasi clampInt
		height:   uint16(clampInt(height, 0, 65535)), //nolint:gosec // dibatasi clampInt
		timebase: uint32(clampInt(fps, 1, 65535)),    //nolint:gosec // dibatasi clampInt
	}
}

// clampInt menjepit nilai ke rentang [lo, hi].
func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// writeHeader menulis header file IVF (dipanggil sekali, sebelum frame pertama).
func (v *ivfWriter) writeHeader() error {
	var h [32]byte
	copy(h[0:4], "DKIF")
	binary.LittleEndian.PutUint16(h[4:6], 0)  // version
	binary.LittleEndian.PutUint16(h[6:8], 32) // header length
	copy(h[8:12], "VP80")                     // codec fourcc
	binary.LittleEndian.PutUint16(h[12:14], v.width)
	binary.LittleEndian.PutUint16(h[14:16], v.height)
	binary.LittleEndian.PutUint32(h[16:20], 1)          // timebase denominator
	binary.LittleEndian.PutUint32(h[20:24], v.timebase) // timebase numerator
	binary.LittleEndian.PutUint32(h[24:28], 0)          // frame count (tidak dipakai decoder)
	binary.LittleEndian.PutUint32(h[28:32], 0)          // unused
	v.header = true
	_, err := v.w.Write(h[:])
	return err
}

// writeFrame menulis satu frame VP8 (payload terkompresi apa adanya).
func (v *ivfWriter) writeFrame(frame []byte) error {
	if !v.header {
		if err := v.writeHeader(); err != nil {
			return err
		}
	}
	var h [12]byte
	binary.LittleEndian.PutUint32(h[0:4], uint32(clampInt(len(frame), 0, 1<<31-1))) //nolint:gosec // dijepit clampInt
	binary.LittleEndian.PutUint64(h[4:12], uint64(v.frames)*uint64(1_000_000/v.timebase))
	v.frames++
	if _, err := v.w.Write(h[:]); err != nil {
		return err
	}
	_, err := v.w.Write(frame)
	return err
}
