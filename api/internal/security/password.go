package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"

	"golang.org/x/crypto/scrypt"
)

func PasswordHash(password string) (string, error) {
	var rawSalt [16]byte
	rand.Read(rawSalt[:])
	salt := hex.EncodeToString(rawSalt[:])
	key, err := derivePassword(password, salt)
	if err != nil {
		return "", err
	}
	return salt + ":" + hex.EncodeToString(key), nil
}

func derivePassword(password, salt string) ([]byte, error) {
	// The original store uses the hex salt text as the scrypt input.
	return scrypt.Key([]byte(password), []byte(salt), 16384, 8, 1, 64)
}

func CheckPassword(password, digest string) bool {
	salt, hash, found := strings.Cut(digest, ":")
	if !found || len(salt) != 32 || len(hash) != 128 {
		return false
	}
	expected, err := hex.DecodeString(hash)
	if err != nil {
		return false
	}
	key, err := derivePassword(password, salt)
	return err == nil && subtle.ConstantTimeCompare(key, expected) == 1
}

func NewToken() string {
	bytes := make([]byte, 32)
	rand.Read(bytes)
	return base64.RawURLEncoding.EncodeToString(bytes)
}
