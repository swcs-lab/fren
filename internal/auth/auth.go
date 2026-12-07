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

func NewAPIKey() (plain, hash, prefix string, err error) {
	buf := make([]byte, 32)
	if _, err = rand.Read(buf); err != nil {
		return "", "", "", err
	}
	plain = hex.EncodeToString(buf)
	hash = HashAPIKey(plain)
	prefix = plain[:8]
	return
}

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// VerifyPassword menerima hash bcrypt; hash kosong berarti memakai default.
func VerifyPassword(pw, hash string) bool {
	if hash == "" {
		return subtle.ConstantTimeCompare([]byte(pw), []byte(DefaultPassword)) == 1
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
