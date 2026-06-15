package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

type Config struct {
	Name      string            `json:"NAME"`
	Listen    string            `json:"listen"`
	Port      int               `json:"port"`
	SNI       string            `json:"sni"`
	Transport TransportConfig   `json:"transport"`
	Crypto    CryptoConfig      `json:"crypto"`
	TLS       TLSConfig         `json:"tls"`
	Limits    LimitsConfig      `json:"limits"`
	Upstream  *UpstreamConfig   `json:"upstream,omitempty"`
	Meta      map[string]string `json:"meta,omitempty"`
}

type UpstreamConfig struct {
	Enabled      bool     `json:"enabled"`
	Address      string   `json:"address"`
	Port         int      `json:"port"`
	SNI          string   `json:"sni"`
	Path         string   `json:"path"`
	ALPN         []string `json:"alpn"`
	Username     string   `json:"username"`
	PasswordHash string   `json:"password_hash"`
	ConfigName   string   `json:"config_name"`
	Insecure     bool     `json:"insecure"`
	Link         string   `json:"link,omitempty"`
}

type TransportConfig struct {
	Type          string   `json:"type"`
	Path          string   `json:"path"`
	ALPN          []string `json:"alpn"`
	ReadBufferKB  int      `json:"read_buffer_kb"`
	WriteBufferKB int      `json:"write_buffer_kb"`
	MaxFrameKB    int      `json:"max_frame_kb"`
}

type CryptoConfig struct {
	KDF         string `json:"kdf"`
	KeyExchange string `json:"key_exchange"`
	AEAD        string `json:"aead"`
}

type TLSConfig struct {
	CertFile   string `json:"cert_file"`
	KeyFile    string `json:"key_file"`
	MinVersion string `json:"min_version"`
}

type LimitsConfig struct {
	HandshakeTimeoutSec int `json:"handshake_timeout_sec"`
	IdleTimeoutSec      int `json:"idle_timeout_sec"`
	DialTimeoutSec      int `json:"dial_timeout_sec"`
	MaxConnections      int `json:"max_connections"`
}

type FileConfig struct {
	Path   string
	Config Config
}

func FastDefaults(port int, sni, name string) Config {
	if strings.TrimSpace(name) == "" {
		name = "Fast Config"
	}
	if strings.TrimSpace(sni) == "" {
		sni = "www.cloudflare.com"
	}
	return Config{
		Name:   name,
		Listen: "0.0.0.0",
		Port:   port,
		SNI:    sni,
		Transport: TransportConfig{
			Type:          "tls-ws",
			Path:          "/ws",
			ALPN:          []string{"http/1.1"},
			ReadBufferKB:  128,
			WriteBufferKB: 128,
			MaxFrameKB:    64,
		},
		Crypto: CryptoConfig{
			KDF:         "hkdf-sha256",
			KeyExchange: "x25519",
			AEAD:        "chacha20-poly1305",
		},
		TLS: TLSConfig{
			MinVersion: "1.3",
		},
		Limits: LimitsConfig{
			HandshakeTimeoutSec: 8,
			IdleTimeoutSec:      120,
			DialTimeoutSec:      8,
			MaxConnections:      30000,
		},
		Meta: map[string]string{
			"profile":   "maximum-speed",
			"udp_relay": "enabled",
		},
	}
}

func (c Config) IsChain() bool {
	return c.Upstream != nil && c.Upstream.Enabled && strings.TrimSpace(c.Upstream.Address) != ""
}

func (c Config) Validate() error {
	if strings.TrimSpace(c.Name) == "" {
		return errors.New("NAME is required")
	}
	if c.Port <= 0 || c.Port > 65535 {
		return fmt.Errorf("invalid port: %d", c.Port)
	}
	if strings.TrimSpace(c.SNI) == "" {
		return errors.New("sni is required")
	}
	if c.Transport.Type == "" {
		return errors.New("transport.type is required")
	}
	if c.Transport.Path == "" {
		return errors.New("transport.path is required")
	}
	if c.Transport.MaxFrameKB <= 0 {
		return errors.New("transport.max_frame_kb must be > 0")
	}
	if c.Limits.MaxConnections <= 0 {
		return errors.New("limits.max_connections must be > 0")
	}
	if c.Upstream != nil && c.Upstream.Enabled {
		if strings.TrimSpace(c.Upstream.Address) == "" {
			return errors.New("upstream.address is required when upstream is enabled")
		}
		if c.Upstream.Port <= 0 || c.Upstream.Port > 65535 {
			return fmt.Errorf("invalid upstream.port: %d", c.Upstream.Port)
		}
		if strings.TrimSpace(c.Upstream.SNI) == "" {
			return errors.New("upstream.sni is required when upstream is enabled")
		}
		if strings.TrimSpace(c.Upstream.Path) == "" {
			return errors.New("upstream.path is required when upstream is enabled")
		}
		if strings.TrimSpace(c.Upstream.Username) == "" || strings.TrimSpace(c.Upstream.PasswordHash) == "" {
			return errors.New("upstream.username and upstream.password_hash are required when upstream is enabled")
		}
	}
	return nil
}

func (c Config) Clone() Config {
	b, _ := json.Marshal(c)
	var out Config
	_ = json.Unmarshal(b, &out)
	return out
}
