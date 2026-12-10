package api

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/draw"
	"image/jpeg"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"sawang-face-recognition/internal/auth"
	"sawang-face-recognition/internal/config"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
	"sawang-face-recognition/internal/usecase"
	"sawang-face-recognition/models"
)

const root = "../.."

func testServer(t *testing.T) (*httptest.Server, *store.Store, string, *Server) {
	t.Helper()
	cfg := &config.Config{StorageDir: t.TempDir(), JWTSecret: "test-secret", Port: "0", AppEnv: "development"}
	st, err := store.Open(cfg.DatabasePath(), cfg.PhotosDir(), cfg.ModelsDir())
	if err != nil {
		t.Fatal(err)
	}
	key := "test-api-key-123456"
	if _, err := st.InsertAPIKey("test", key[:8], key[len(key)-4:], auth.HashAPIKey(key)); err != nil {
		t.Fatal(err)
	}
	dir, err := models.EnsureDir(filepath.Join(cfg.StorageDir, "models", "_embedded"))
	if err != nil {
		t.Fatal(err)
	}
	rec, err := face.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(rec.Close)
	app := New(cfg, st, rec, usecase.New(usecase.Deps{Persons: st, Vectors: st, Reviews: st, Logs: st, Settings: st}))
	srv := httptest.NewServer(app.Routes())
	t.Cleanup(srv.Close)
	return srv, st, key, app
}

func multipartImage(t *testing.T, path, field string) (*bytes.Buffer, string) {
	t.Helper()
	data, err := os.ReadFile(path) //nolint:gosec // fixture test
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile(field, filepath.Base(path))
	_, _ = fw.Write(data)
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

// loginSession mengembalikan client dengan cookie sesi dashboard.
func loginSession(t *testing.T, srv *httptest.Server) *http.Client {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	form := url.Values{"password": {"12345678"}}
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/login", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Origin", srv.URL)
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusSeeOther {
		t.Fatalf("login = %d", resp.StatusCode)
	}
	return client
}

func multipartPairs(t *testing.T, a, b []byte) (*bytes.Buffer, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for name, data := range map[string][]byte{"image1": a, "image2": b} {
		fw, err := mw.CreateFormFile(name, name+".img")
		if err != nil {
			t.Fatal(err)
		}
		_, _ = fw.Write(data)
	}
	_ = mw.Close()
	return &buf, mw.FormDataContentType()
}

func sideBySideJPEG(t *testing.T, paths ...string) []byte {
	t.Helper()
	imgs := make([]image.Image, 0, len(paths))
	width, height := 0, 0
	for _, p := range paths {
		f, err := os.Open(p) //nolint:gosec // fixture test
		if err != nil {
			t.Fatal(err)
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatal(err)
		}
		imgs = append(imgs, img)
		width += img.Bounds().Dx()
		if img.Bounds().Dy() > height {
			height = img.Bounds().Dy()
		}
	}
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	x := 0
	for _, img := range imgs {
		draw.Draw(canvas, image.Rect(x, 0, x+img.Bounds().Dx(), img.Bounds().Dy()), img, image.Point{}, draw.Src)
		x += img.Bounds().Dx()
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: 92}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func blankJPEG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 200, 200)), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// oversizedPNG membuat header PNG valid berukuran 10000x5000 (50 MP) tanpa data piksel.
func oversizedPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	buf.Write([]byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a})
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 10000)
	binary.BigEndian.PutUint32(ihdr[4:], 5000)
	ihdr[8], ihdr[9] = 8, 2 // bit depth 8, truecolor
	writeChunk := func(typ string, data []byte) {
		var length [4]byte
		binary.BigEndian.PutUint32(length[:], uint32(len(data))) //nolint:gosec // chunk pendek
		buf.Write(length[:])
		buf.WriteString(typ)
		buf.Write(data)
		crc := crc32.NewIEEE()
		_, _ = crc.Write([]byte(typ))
		_, _ = crc.Write(data)
		var sum [4]byte
		binary.BigEndian.PutUint32(sum[:], crc.Sum32())
		buf.Write(sum[:])
	}
	writeChunk("IHDR", ihdr)
	writeChunk("IEND", nil)
	return buf.Bytes()
}

func mustCIDR(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	_, n, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// rotateCCW membuat salinan gambar diputar 90° berlawanan arah jarum jam.
func rotateCCW(img image.Image) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, h, w))
	for y := range h {
		for x := range w {
			dst.Set(y, w-1-x, img.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

func withExifOrientation(t *testing.T, raw []byte, o uint16) []byte {
	t.Helper()
	tiff := make([]byte, 0, 32)
	tiff = append(tiff, 'I', 'I', 42, 0, 8, 0, 0, 0, 1, 0)
	entry := make([]byte, 12)
	binary.LittleEndian.PutUint16(entry[0:], 0x0112)
	binary.LittleEndian.PutUint16(entry[2:], 3)
	binary.LittleEndian.PutUint32(entry[4:], 1)
	binary.LittleEndian.PutUint16(entry[8:], o)
	tiff = append(tiff, entry...)
	tiff = append(tiff, 0, 0, 0, 0)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := make([]byte, 0, 4+len(payload))
	seg = append(seg, 0xff, 0xe1, 0, 0)
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2)) //nolint:gosec // payload test kecil
	seg = append(seg, payload...)
	out := append([]byte{}, raw[:2]...)
	out = append(out, seg...)
	out = append(out, raw[2:]...)
	return out
}
