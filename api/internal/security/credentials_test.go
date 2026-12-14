package security

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
)

func TestCredentialEncryption(t *testing.T) {
	key := bytes.Repeat([]byte{0x31}, 32)
	const id, user, secret = "entry-A", "用户:reader", " 密文测试\n<&>\x00:%# "
	first, err := SealCredentials(key, id, user, secret)
	if err != nil {
		t.Fatal(err)
	}
	second, err := SealCredentials(key, id, user, secret)
	if err != nil || first == second || !strings.HasPrefix(first, "v1:") {
		t.Fatal("expected versioned ciphertext with a fresh nonce")
	}
	if strings.Contains(first, user) || strings.Contains(first, secret) {
		t.Fatal("plaintext present in saved ciphertext")
	}
	gotUser, gotSecret, err := OpenCredentials(key, id, first)
	if err != nil || gotUser != user || gotSecret != secret {
		t.Fatal("encryption failed to preserve exact credential bytes")
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(first, "v1:"))
	if err != nil {
		t.Fatal("invalid ciphertext encoding")
	}
	raw[len(raw)-1] ^= 1
	for _, tc := range []struct {
		name      string
		key       []byte
		id, input string
	}{
		{"wrong key", bytes.Repeat([]byte{0x32}, 32), id, first},
		{"short key", key[:16], id, first},
		{"swapped rows", key, "entry-B", first},
		{"unknown version", key, id, "v2:" + first[3:]},
		{"damaged tag", key, id, "v1:" + base64.StdEncoding.EncodeToString(raw)},
		{"invalid Base64", key, id, "v1:!" + secret},
		{"unexpected newline", key, id, first + "\n"},
		{"truncated", key, id, first[:11]},
		{"oversized", key, id, first + strings.Repeat("a", 4096)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account, password, err := OpenCredentials(tc.key, tc.id, tc.input)
			if err != errCredentialCipher || account != "" || password != "" {
				t.Fatal("invalid input must fail with no credential details")
			}
		})
	}
}

func TestCredentialWithoutAccount(t *testing.T) {
	key := bytes.Repeat([]byte{0x34}, 32)
	for _, secret := range []string{"a", "令牌+测试/带符号==", strings.Repeat("k", 3039)} {
		ciphertext, err := SealCredentials(key, "secret-only", "", secret)
		if err != nil {
			t.Fatal(err)
		}
		account, password, err := OpenCredentials(key, "secret-only", ciphertext)
		if err != nil || account != "" || password != secret {
			t.Fatal("credential without an account failed to round trip")
		}
	}
}

func TestCredentialStorageLimit(t *testing.T) {
	key := bytes.Repeat([]byte{0x41}, 32)
	secret := strings.Repeat("a", 3038)
	ciphertext, err := SealCredentials(key, "A", "u", secret)
	if err != nil || len(ciphertext) > 4096 {
		t.Fatal("maximum payload did not fit database column")
	}
	if _, value, err := OpenCredentials(key, "A", ciphertext); err != nil || value != secret {
		t.Fatal("maximum payload round trip failed")
	}
	for _, tc := range []struct {
		key                []byte
		id, user, password string
	}{
		{key, "A", "u", secret + "a"},
		{key[:24], "A", "u", secret},
		{key, "", "u", secret},
		{key, "A", "", ""},
		{key, "A", "u", ""},
	} {
		if value, err := SealCredentials(tc.key, tc.id, tc.user, tc.password); err != errCredentialCipher || value != "" {
			t.Fatal("invalid input returned a ciphertext")
		}
	}
}
