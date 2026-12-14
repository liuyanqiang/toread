// Package config loads one explicitly selected API environment from disk.
package config

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"go.yaml.in/yaml/v3"
)

type Config struct {
	Environment   string
	MySQL         *mysql.Config `json:"-" yaml:"-"`
	CredentialKey []byte        `json:"-" yaml:"-"`
}

type fileConfig struct {
	Environment string        `yaml:"environment"`
	MySQL       mysqlSettings `yaml:"mysql"`
	Credentials struct {
		Key string `yaml:"key"`
	} `yaml:"credentials"`
}

type mysqlSettings struct {
	Host     string `yaml:"host"`
	Port     string `yaml:"port"`
	Socket   string `yaml:"socket"`
	Database string `yaml:"database"`
	User     string `yaml:"user"`
	Password string `yaml:"password"`
}

// Load reads only <dir>/<env>.yml. The declaration inside the file guards
// against accidentally copying a test configuration over a production one.
func Load(dir, env string) (*Config, error) {
	if env != "test" && env != "prod" {
		return nil, errors.New("environment must be test or prod")
	}
	if strings.TrimSpace(dir) == "" {
		return nil, errors.New("configuration directory is required")
	}
	file, err := os.Open(filepath.Join(dir, env+".yml"))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("server configuration must be a regular file")
	}
	// Decoder errors can quote values (including passwords). Only report the
	// file and the failed check. Never return the raw YAML error.
	var values fileConfig
	decoder := yaml.NewDecoder(file)
	decoder.KnownFields(true)
	if err := decoder.Decode(&values); err != nil {
		return nil, fmt.Errorf("invalid %s.yml: check YAML syntax, field names and duplicate keys", env)
	}
	if err := decoder.Decode(&yaml.Node{}); err != io.EOF {
		return nil, fmt.Errorf("%s.yml must contain a single YAML document", env)
	}
	if values.Environment != env {
		return nil, fmt.Errorf("environment must be %s in %s.yml", env, env)
	}
	db, err := values.MySQL.config(env)
	if err != nil {
		return nil, err
	}
	cfg := &Config{Environment: env, MySQL: db}
	if encoded := values.Credentials.Key; encoded != "" {
		if info.Mode() != 0400 && info.Mode() != 0600 {
			return nil, errors.New("server config with credentials.key must have mode 0400 or 0600")
		}
		cfg.CredentialKey, err = decodeCredentialKey(encoded)
		if err != nil {
			return nil, err
		}
	}
	return cfg, nil
}

func (settings mysqlSettings) config(env string) (*mysql.Config, error) {
	cfg := mysql.NewConfig()
	cfg.User, cfg.Passwd, cfg.DBName = settings.User, settings.Password, settings.Database
	if strings.TrimSpace(cfg.User) == "" || strings.TrimSpace(cfg.DBName) == "" {
		return nil, errors.New("mysql.user and mysql.database are required")
	}
	if socket := strings.TrimSpace(settings.Socket); socket != "" {
		cfg.Net, cfg.Addr = "unix", socket
	} else {
		host, port := strings.TrimSpace(settings.Host), settings.Port
		if host == "" {
			if env == "prod" {
				return nil, errors.New("mysql.host or mysql.socket is required for prod")
			}
			host = "127.0.0.1"
		}
		if port == "" {
			port = "3306"
		}
		if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
			return nil, errors.New("mysql.port must be an integer between 1 and 65535")
		}
		cfg.Net, cfg.Addr = "tcp", net.JoinHostPort(host, port)
	}
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.Timeout, cfg.ReadTimeout, cfg.WriteTimeout = 4*time.Second, 10*time.Second, 10*time.Second
	return cfg, nil
}

const credentialKeySize = 32

var errCredentialKey = errors.New("credentials.key must be 32 bytes encoded as standard Base64")

func decodeCredentialKey(encoded string) ([]byte, error) {
	if len(encoded) != base64.StdEncoding.EncodedLen(credentialKeySize) {
		return nil, errCredentialKey
	}
	key, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(key) != credentialKeySize {
		clear(key)
		return nil, errCredentialKey
	}
	return key, nil
}
