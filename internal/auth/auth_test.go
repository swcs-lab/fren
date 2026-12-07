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
	plain, hash, prefix, err := NewAPIKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(plain) < 32 || HashAPIKey(plain) != hash || prefix != plain[:8] {
		t.Fatal("api key tidak konsisten")
	}
}
