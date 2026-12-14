package config

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, dir, env, body string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(dir, env+".yml")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

const testConfig = `environment: test
mysql:
  database: testdb
  user: test_user
`

func TestEnvironmentSelection(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ENVIRONMENT", "prod")
	t.Setenv("MYSQL_DATABASE", "ignored")
	writeConfig(t, dir, "test", testConfig, 0600)
	if cfg, err := Load(dir, "prod"); !errors.Is(err, os.ErrNotExist) || cfg != nil {
		t.Fatal("missing prod configuration must not fall back to test")
	}
	const production = `# production
environment: prod
mysql:
  host: prod.invalid
  port: 3307
  database: proddb
  user: prod_user
  password: '  a=b: c # ''quoted'' "text"  '
`
	writeConfig(t, dir, "prod", strings.ReplaceAll(production, "\n", "\r\n"), 0600)
	for _, env := range []string{"", "staging", "prod ", "PROD", "./test", "../prod"} {
		if cfg, err := Load(dir, env); err == nil || cfg != nil {
			t.Errorf("unexpected acceptance of %q", env)
		}
	}
	test, err := Load(dir, "test")
	if err != nil || test.Environment != "test" || test.MySQL.Addr != "127.0.0.1:3306" || test.MySQL.DBName != "testdb" {
		t.Fatal("test configuration was not selected")
	}
	prod, err := Load(dir, "prod")
	if err != nil || prod.Environment != "prod" || prod.MySQL.Net != "tcp" || prod.MySQL.Addr != "prod.invalid:3307" ||
		prod.MySQL.DBName != "proddb" || prod.MySQL.User != "prod_user" {
		t.Fatal("incorrect production database configuration")
	}
	if prod.MySQL.Passwd != `  a=b: c # 'quoted' "text"  ` {
		t.Fatal("password must preserve quoted whitespace and punctuation")
	}
}

func TestConfigPath(t *testing.T) {
	if cfg, err := Load("", "test"); err == nil || cfg != nil {
		t.Fatal("empty directory must not fall back to the working directory")
	}
	dir := t.TempDir()
	const legacy = "ENVIRONMENT=test\nMYSQL_DATABASE=testdb\nMYSQL_USER=test_user\n"
	if err := os.WriteFile(filepath.Join(dir, "test.env"), []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load(dir, "test"); !errors.Is(err, os.ErrNotExist) || cfg != nil {
		t.Fatal("missing YAML configuration must not fall back to a legacy .env file")
	}
	if err := os.Mkdir(filepath.Join(dir, "test.yml"), 0700); err != nil {
		t.Fatal(err)
	}
	if cfg, err := Load(dir, "test"); err == nil || cfg != nil {
		t.Fatal("configuration must be a regular file")
	}
}

func TestMySQLSocket(t *testing.T) {
	dir := t.TempDir()
	const config = `environment: prod
mysql:
  database: proddb
  user: prod_user
  socket: /tmp/service.sock
`
	writeConfig(t, dir, "prod", config, 0600)
	cfg, err := Load(dir, "prod")
	if err != nil || cfg.MySQL.Net != "unix" || cfg.MySQL.Addr != "/tmp/service.sock" {
		t.Fatal("incorrect MySQL socket configuration")
	}
}

func TestMySQLPortBounds(t *testing.T) {
	for _, port := range []string{"1", "65535"} {
		dir := t.TempDir()
		writeConfig(t, dir, "test", testConfig+"  port: "+port+"\n", 0600)
		cfg, err := Load(dir, "test")
		if err != nil || cfg.MySQL.Addr != "127.0.0.1:"+port {
			t.Fatalf("valid MySQL port %s not used", port)
		}
	}
}

func TestInvalidConfiguration(t *testing.T) {
	for _, tc := range []struct{ name, env, data string }{
		{"empty file", "test", ""},
		{"wrong environment", "prod", testConfig + "  host: db.invalid\n"},
		{"missing environment", "test", "mysql:\n  database: testdb\n  user: test_user\n"},
		{"missing host", "prod", "environment: prod\nmysql:\n  database: proddb\n  user: prod_user\n"},
		{"missing user", "test", "environment: test\nmysql:\n  database: testdb\n"},
		{"missing database", "test", "environment: test\nmysql:\n  user: test_user\n"},
		{"duplicate environment", "test", testConfig + "environment: test\n"},
		{"duplicate user", "test", testConfig + "  user: private-value\n"},
		{"unknown top-level key", "test", testConfig + "private-value: unexpected\n"},
		{"unknown mysql key", "test", testConfig + "  passwrod: private-value\n"},
		{"unknown credential key", "test", testConfig + "credentials:\n  file: private-value\n"},
		{"malformed quoted value", "test", testConfig + "  password: 'private-value\n"},
		{"multiple documents", "test", testConfig + "---\n" + testConfig},
		{"malformed second document", "test", testConfig + "---\n'private-value\n"},
		{"invalid port", "test", testConfig + "  port: private-value\n"},
		{"zero port", "test", testConfig + "  port: 0\n"},
		{"negative port", "test", testConfig + "  port: -1\n"},
		{"out of range port", "test", testConfig + "  port: 65536\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, tc.env, tc.data, 0600)
			cfg, err := Load(dir, tc.env)
			if err == nil || cfg != nil || strings.Contains(err.Error(), "private-value") {
				t.Fatal("invalid configuration must fail without revealing values")
			}
		})
	}
}

func TestCredentialConfig(t *testing.T) {
	key := make([]byte, credentialKeySize)
	rand.Read(key)
	encoded := base64.StdEncoding.EncodeToString(key)
	t.Setenv("CREDENTIAL_KEY", "ignored")
	inline := "credentials:\n  key: \"" + encoded + "\"\n"
	for _, tc := range []struct {
		name, settings string
		mode           os.FileMode
		wantKey        []byte
		wantError      bool
	}{
		{"inline", inline, 0600, key, false},
		{"read-only", inline, 0400, key, false},
		{"omitted", "", 0600, nil, false},
		{"empty", "credentials:\n  key: \"\"\n", 0600, nil, false},
		{"invalid", "credentials:\n  key: \"" + encoded[:20] + "\"\n", 0600, nil, true},
		{"duplicates", inline + "  key: \"\"\n", 0600, nil, true},
		{"group readable", inline, 0640, nil, true},
		{"world readable", inline, 0604, nil, true},
		{"executable", inline, 0700, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeConfig(t, dir, "test", testConfig+tc.settings, tc.mode)
			cfg, err := Load(dir, "test")
			if tc.wantError {
				if err == nil || cfg != nil || strings.Contains(err.Error(), encoded[:12]) {
					t.Fatal("invalid configuration must fail without revealing key material")
				}
				return
			}
			if err != nil || !bytes.Equal(cfg.CredentialKey, tc.wantKey) {
				t.Fatal("incorrect credential configuration")
			}
		})
	}
}

func TestDecodeCredentialKey(t *testing.T) {
	key := bytes.Repeat([]byte{0x54}, credentialKeySize)
	line := base64.StdEncoding.EncodeToString(key)
	if got, err := decodeCredentialKey(line); err != nil || !bytes.Equal(got, key) {
		t.Fatal("valid key failed to decode")
	}
	for _, value := range []string{
		"", line + "\n", line + " ", line[:12] + "\r" + line[13:], strings.Repeat("!", len(line)),
		base64.StdEncoding.EncodeToString(key[:31]), base64.StdEncoding.EncodeToString(append(key, 1)),
		line[:len(line)-2] + "R=",
	} {
		if got, err := decodeCredentialKey(value); err != errCredentialKey || got != nil {
			t.Fatal("invalid key not rejected safely")
		}
	}
}
