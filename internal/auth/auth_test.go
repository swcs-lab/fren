package auth

import (
	"testing"
	"time"
)

func TestPassword(t *testing.T) {
	if !VerifyPassword("12345678", "") {
		t.Fatal("default password harus cocok")
	}
	if VerifyPassword("salah", "") {
		t.Fatal("password salah harus gagal")
	}
	h, err := HashPassword("rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("rahasia123", h) || VerifyPassword("lain", h) {
		t.Fatal("hash password salah")
	}
}

func TestJWT(t *testing.T) {
	token, err := IssueJWT("secret", "pv1", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if err := ParseJWT("secret", token, "pv1"); err != nil {
		t.Fatalf("token valid: %v", err)
	}
	if err := ParseJWT("secret", token, "pv2"); err == nil {
		t.Fatal("pv salah harus ditolak")
	}
	if err := ParseJWT("lain", token, "pv1"); err == nil {
		t.Fatal("secret salah harus ditolak")
	}
}

func TestAPIKey(t *testing.T) {
	plain, hash, prefix, suffix, err := NewAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) < 32 || HashAPIKey(plain) != hash {
		t.Fatal("api key tidak konsisten")
	}
	// prefix dan suffix adalah potongan key asli, bukan key penuh
	if prefix != plain[:8] || suffix != plain[len(plain)-4:] {
		t.Fatal("prefix/suffix tidak sesuai")
	}
	if len(prefix)+len(suffix) >= len(plain) {
		t.Fatal("prefix+suffix tidak boleh mengungkap seluruh key")
	}
}

func TestKeyPartsShort(t *testing.T) {
	if p, s := KeyParts("abc"); p != "abc" || s != "" {
		t.Fatalf("key pendek = %q %q", p, s)
	}
	if p, s := KeyParts("abcdefghijkl"); p != "abcdefgh" || s != "" {
		t.Fatalf("12 char = %q %q", p, s)
	}
}

func TestFailedLoginTimingEqualized(t *testing.T) {
	h, err := HashPassword("rahasia123")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if VerifyPassword("salah", "") {
		t.Fatal("default password salah harus gagal")
	}
	defaultFail := time.Since(start)
	start = time.Now()
	if VerifyPassword("salah", h) {
		t.Fatal("bcrypt salah harus gagal")
	}
	bcryptFail := time.Since(start)
	if defaultFail < 5*time.Millisecond {
		t.Fatalf("jalur default terlalu cepat (%v): bcrypt dummy tidak jalan", defaultFail)
	}
	if defaultFail > 3*bcryptFail {
		t.Fatalf("durasi tidak sebanding: default=%v bcrypt=%v", defaultFail, bcryptFail)
	}
}
