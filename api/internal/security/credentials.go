package security

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"strings"
)

const (
	CredentialVersion    = "v1:"
	CredentialKeySize    = 32
	credentialColumnSize = 4096
)

var errCredentialCipher = errors.New("database credential encryption or authentication failed")

func credentialAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != CredentialKeySize {
		return nil, errCredentialCipher
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errCredentialCipher
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func credentialAAD(entryID string) []byte {
	return []byte("toread/database-credentials/" + CredentialVersion + entryID)
}

func SealCredentials(key []byte, entryID, account, password string) (string, error) {
	gcm, err := credentialAEAD(key)
	if err != nil || entryID == "" || password == "" {
		return "", errCredentialCipher
	}
	// A zero account length represents a password or API key without a username.
	size := 2 + len(account) + len(password)
	if len(CredentialVersion)+base64.StdEncoding.EncodedLen(size+gcm.Overhead()) > credentialColumnSize {
		return "", errCredentialCipher
	}
	plain := make([]byte, size)
	defer clear(plain)
	binary.BigEndian.PutUint16(plain, uint16(len(account)))
	copy(plain[2:], account)
	copy(plain[2+len(account):], password)
	sealed := gcm.Seal(nil, nil, plain, credentialAAD(entryID))
	return CredentialVersion + base64.StdEncoding.EncodeToString(sealed), nil
}

func OpenCredentials(key []byte, entryID, ciphertext string) (account, password string, err error) {
	encoded, ok := strings.CutPrefix(ciphertext, CredentialVersion)
	if !ok || entryID == "" || len(ciphertext) > credentialColumnSize || strings.ContainsAny(encoded, "\r\n") {
		return "", "", errCredentialCipher
	}
	gcm, err := credentialAEAD(key)
	if err != nil {
		return "", "", errCredentialCipher
	}
	sealed, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(sealed) < gcm.Overhead()+3 {
		return "", "", errCredentialCipher
	}
	plain, err := gcm.Open(nil, nil, sealed, credentialAAD(entryID))
	if err != nil {
		return "", "", errCredentialCipher
	}
	defer clear(plain)
	end := 2 + int(binary.BigEndian.Uint16(plain))
	if end >= len(plain) {
		return "", "", errCredentialCipher
	}
	return string(plain[2:end]), string(plain[end:]), nil
}
