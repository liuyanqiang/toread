package main

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
)

const (
	credentialVersion    = "v1:"
	credentialKeySize    = 32
	credentialColumnSize = 4096
)

var (
	errCredentialKeyFile = errors.New("database credential key unavailable or invalid")
	errCredentialCipher  = errors.New("database credential encryption or authentication failed")
)

// readCredentialKey accepts a single standard Base64 line, with an optional final newline.
func readCredentialKey(path string) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() {
		return nil, errCredentialKeyFile
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errCredentialKeyFile
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !os.SameFile(before, info) || (info.Mode() != 0400 && info.Mode() != 0600) {
		return nil, errCredentialKeyFile
	}
	width := base64.StdEncoding.EncodedLen(credentialKeySize)
	raw, err := io.ReadAll(io.LimitReader(f, int64(width+3)))
	if err != nil {
		return nil, errCredentialKeyFile
	}
	defer clear(raw)
	if line, ok := bytes.CutSuffix(raw, []byte("\n")); ok {
		raw = bytes.TrimSuffix(line, []byte("\r"))
	}
	if len(raw) != width {
		return nil, errCredentialKeyFile
	}
	key := make([]byte, base64.StdEncoding.DecodedLen(width))
	n, err := base64.StdEncoding.Strict().Decode(key, raw)
	if err != nil || n != credentialKeySize {
		clear(key)
		return nil, errCredentialKeyFile
	}
	return key[:n], nil
}

func credentialAEAD(key []byte) (cipher.AEAD, error) {
	if len(key) != credentialKeySize {
		return nil, errCredentialCipher
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errCredentialCipher
	}
	return cipher.NewGCMWithRandomNonce(block)
}

func credentialAAD(entryID string) []byte {
	return []byte("toread/database-credentials/" + credentialVersion + entryID)
}

func sealCredentials(key []byte, entryID, account, password string) (string, error) {
	gcm, err := credentialAEAD(key)
	if err != nil || entryID == "" || password == "" {
		return "", errCredentialCipher
	}
	// A zero account length represents a password or API key without a username.
	size := 2 + len(account) + len(password)
	if len(credentialVersion)+base64.StdEncoding.EncodedLen(size+gcm.Overhead()) > credentialColumnSize {
		return "", errCredentialCipher
	}
	plain := make([]byte, size)
	defer clear(plain)
	binary.BigEndian.PutUint16(plain, uint16(len(account)))
	copy(plain[2:], account)
	copy(plain[2+len(account):], password)
	sealed := gcm.Seal(nil, nil, plain, credentialAAD(entryID))
	return credentialVersion + base64.StdEncoding.EncodeToString(sealed), nil
}

func openCredentials(key []byte, entryID, ciphertext string) (account, password string, err error) {
	encoded, ok := strings.CutPrefix(ciphertext, credentialVersion)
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
