// Package auth menangani API key, password dashboard, dan JWT.
package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

const DefaultPassword = "12345678"

func HashAPIKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return hex.EncodeToString(sum[:])
}

// NewAPIKey membuat key acak 64 hex. Prefix dan suffix adalah satu-satunya bagian
// yang boleh dikirim ke klien; sisanya hanya tersimpan sebagai hash.
func NewAPIKey() (plain, hash, prefix, suffix string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", "", err
	}
	plain = hex.EncodeToString(buf)
	hash = HashAPIKey(plain)
	prefix, suffix = KeyParts(plain)
	return
}

// KeyParts memotong plain key menjadi prefix (8 char) dan suffix (4 char terakhir).
// Dua bagian ini yang dipakai UI untuk menampilkan key tanpa membocorkan isinya.
func KeyParts(plain string) (prefix, suffix string) {
	prefix, suffix = plain, ""
	if len(plain) > 8 {
		prefix = plain[:8]
	}
	if len(plain) > 12 {
		suffix = plain[len(plain)-4:]
	}
	return prefix, suffix
}

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// dummyHash menyamakan durasi jalur gagal saat password masih default.
var dummyHash, _ = bcrypt.GenerateFromPassword([]byte("sawang-dummy-password"), bcrypt.DefaultCost)

// VerifyPassword menerima hash bcrypt; hash kosong berarti memakai default.
func VerifyPassword(pw, hash string) bool {
	if hash == "" {
		if subtle.ConstantTimeCompare([]byte(pw), []byte(DefaultPassword)) == 1 {
			return true
		}
		_ = bcrypt.CompareHashAndPassword(dummyHash, []byte(pw))
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// PasswordVerifier dipakai sebagai klaim pv agar token lama mati saat password berubah.
func PasswordVerifier(secret, hash string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(hash))
	return hex.EncodeToString(m.Sum(nil))[:8]
}

func IssueJWT(secret, pv string, ttl time.Duration) (string, error) {
	claims := jwt.MapClaims{
		"sub": "dashboard",
		"iat": time.Now().Unix(),
		"exp": time.Now().Add(ttl).Unix(),
		"pv":  pv,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
}

func ParseJWT(secret, token, wantPV string) error {
	parsed, err := jwt.Parse(token, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil || !parsed.Valid {
		return errors.New("invalid token")
	}
	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return errors.New("invalid claims")
	}
	pv, _ := claims["pv"].(string)
	if subtle.ConstantTimeCompare([]byte(pv), []byte(wantPV)) != 1 {
		return errors.New("token revoked")
	}
	return nil
}
