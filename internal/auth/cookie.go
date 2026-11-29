package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
)

const secretKey = "super-secret-key"
const CookieName = "user_id"

// sentinel errors — хендлеры решают по ним, что делать с пользователем
var (
	ErrNoCookie  = errors.New("no user_id cookie")
	ErrBadFormat = errors.New("cookie value has bad format")
	ErrBadSign   = errors.New("cookie signature mismatch")
)

func NewUserID() string {
	b := make([]byte, 16)
	rand.Read(b) // crypto/rand практически не ошибается, но id всё равно уникальный
	return hex.EncodeToString(b)
}

func sign(id string) string {
	h := hmac.New(sha256.New, []byte(secretKey))
	h.Write([]byte(id))
	return hex.EncodeToString(h.Sum(nil))
}

// MakeCookie собирает cookie вида "userID:signature"
func MakeCookie(id string) *http.Cookie {
	return &http.Cookie{
		Name:  CookieName,
		Value: id + ":" + sign(id),
		Path:  "/",
	}
}

// ParseCookie достаёт id пользователя из подписанной cookie.
func ParseCookie(r *http.Request) (string, error) {
	c, err := r.Cookie(CookieName)
	if err != nil {
		return "", ErrNoCookie
	}

	if c.Value == "" {
		return "", ErrBadFormat
	}

	id, sig, ok := strings.Cut(c.Value, ":")
	if !ok || id == "" {
		return "", ErrBadFormat
	}

	want, _ := hex.DecodeString(sign(id))
	got, err := hex.DecodeString(sig)
	if err != nil {
		return "", ErrBadSign
	}

	if !hmac.Equal(want, got) {
		return "", ErrBadSign
	}

	return id, nil
}