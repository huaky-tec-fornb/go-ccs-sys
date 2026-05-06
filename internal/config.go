package internal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

// --- Types ---

type ListenConfig struct {
	UDPPort int `json:"udp_port"`
}

type Rule struct {
	Match string `json:"match"`
	Type  string `json:"type"`
	IP    string `json:"ip"`
	Port  int    `json:"port"`
	Data  string `json:"data"`
}

type SceneStep struct {
	Type  string `json:"type"`
	MAC   string `json:"mac,omitempty"`
	MS    int    `json:"ms,omitempty"`
	IP    string `json:"ip,omitempty"`
	Port  int    `json:"port,omitempty"`
	Data  string `json:"data,omitempty"`
}

type Scene struct {
	Match string      `json:"match"`
	Steps []SceneStep `json:"steps"`
}

type Config struct {
	Listen *ListenConfig `json:"listen,omitempty"`
	Rules  []Rule        `json:"rules,omitempty"`
	Scenes []Scene       `json:"scenes,omitempty"`
}

// --- Global config holder (atomic) ---

var currentConfig atomic.Value

func SetConfig(cfg *Config) {
	currentConfig.Store(cfg)
}

func GetConfig() *Config {
	v := currentConfig.Load()
	if v == nil {
		return nil
	}
	return v.(*Config)
}

func DefaultConfig() *Config {
	cfg := &Config{
		Listen: &ListenConfig{
			UDPPort: 7788,
		},
		Rules:  []Rule{},
		Scenes: []Scene{},
	}
	return cfg
}

func SaveConfig(path string, cfg *Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0644)
}

// ErrConfigNotFound is returned when config file doesn't exist.
var ErrConfigNotFound = errors.New("config file not found")

// --- Load & Validate ---

func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrConfigNotFound
		}
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg.applyDefaults()
	return &cfg, nil
}

func (c *Config) applyDefaults() {
	if c.Listen == nil {
		c.Listen = &ListenConfig{}
	}
	if c.Listen.UDPPort == 0 {
		c.Listen.UDPPort = 7788
	}
}

func (c *Config) Validate() error {
	for i, r := range c.Rules {
		if r.Match == "" {
			return fmt.Errorf("rules[%d]: match is required", i)
		}
		if r.Type != "tcp" && r.Type != "udp" {
			return fmt.Errorf("rules[%d]: type must be tcp or udp, got %q", i, r.Type)
		}
		if r.IP == "" {
			return fmt.Errorf("rules[%d]: ip is required", i)
		}
		if r.Port <= 0 || r.Port > 65535 {
			return fmt.Errorf("rules[%d]: port out of range", i)
		}
		if _, err := DecodeString(r.Data); err != nil {
			return fmt.Errorf("rules[%d]: invalid data: %w", i, err)
		}
	}
	for i, s := range c.Scenes {
		if s.Match == "" {
			return fmt.Errorf("scenes[%d]: match is required", i)
		}
		if len(s.Steps) == 0 {
			return fmt.Errorf("scenes[%d]: steps is empty", i)
		}
		for j, st := range s.Steps {
			if err := validateStep(st, i, j); err != nil {
				return err
			}
		}
	}
	if c.Listen != nil {
		if c.Listen.UDPPort < 0 || c.Listen.UDPPort > 65535 {
			return errors.New("listen.udp_port out of range")
		}
	}
	return nil
}

func validateStep(st SceneStep, si, sj int) error {
	switch st.Type {
	case "wol":
		if st.MAC == "" {
			return fmt.Errorf("scenes[%d].steps[%d]: mac is required for wol", si, sj)
		}
	case "wait":
		if st.MS <= 0 {
			return fmt.Errorf("scenes[%d].steps[%d]: ms must be > 0 for wait", si, sj)
		}
	case "tcp", "udp":
		if st.IP == "" {
			return fmt.Errorf("scenes[%d].steps[%d]: ip is required", si, sj)
		}
		if st.Port <= 0 || st.Port > 65535 {
			return fmt.Errorf("scenes[%d].steps[%d]: port out of range", si, sj)
		}
		if _, err := DecodeString(st.Data); err != nil {
			return fmt.Errorf("scenes[%d].steps[%d]: invalid data: %w", si, sj, err)
		}
	default:
		return fmt.Errorf("scenes[%d].steps[%d]: unknown type %q", si, sj, st.Type)
	}
	return nil
}

// --- RawMessage: received data from listeners ---

type RawMessage struct {
	Data    []byte
	SrcAddr string
}

// --- BytesToHex: byte slice to uppercase hex string (space-separated) ---

func BytesToHex(data []byte) string {
	s := make([]byte, len(data)*3)
	for i, b := range data {
		if i > 0 {
			s[i*3-1] = ' '
		}
		s[i*3] = "0123456789ABCDEF"[b>>4]
		s[i*3+1] = "0123456789ABCDEF"[b&0x0F]
	}
	if len(data) > 0 {
		return string(s[:len(data)*3-1])
	}
	return ""
}

// --- DecodeString: hex: prefix or plain ---

func DecodeString(s string) ([]byte, error) {
	if strings.HasPrefix(s, "hex:") {
		hexStr := strings.TrimPrefix(s, "hex:")
		hexStr = strings.ReplaceAll(hexStr, " ", "")
		b, err := hex.DecodeString(hexStr)
		if err != nil {
			return nil, fmt.Errorf("hex decode: %w", err)
		}
		return b, nil
	}
	return []byte(s), nil
}

// --- AES-256-GCM encrypt / decrypt ---

// deriveKey produces a 32-byte AES-256 key from an obfuscated seed.
func deriveKey() []byte {
	// XOR-obfuscated seed — no plaintext key in binary
	obf := []byte{
		0xc9, 0xc9, 0xd9, 0x87, 0xc9, 0xc5, 0xc4, 0xcc, 0xc3, 0xcd,
		0x87, 0xcf, 0xc4, 0xc9, 0x87, 0xdc, 0x9b,
	}
	seed := make([]byte, len(obf))
	for i, b := range obf {
		seed[i] = b ^ 0xAA
	}
	h := sha256.Sum256(seed)
	return h[:]
}

// EncryptConfig encrypts plaintext with AES-256-GCM using a random nonce.
// Returns nonce prepended to ciphertext: [12-byte nonce][ciphertext].
func EncryptConfig(plaintext []byte) ([]byte, error) {
	key := deriveKey()
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("gcm: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("nonce: %w", err)
	}
	return gcm.Seal(nonce, nonce, plaintext, nil), nil
}

// decryptConfig decrypts data produced by encryptConfig.
func decryptConfig(data []byte) ([]byte, error) {
	key := deriveKey()
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("aes: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("gcm: %w", err)
	}
	ns := gcm.NonceSize()
	if len(data) < ns {
		return nil, errors.New("ciphertext too short")
	}
	nonce, ciphertext := data[:ns], data[ns:]
	return gcm.Open(nil, nonce, ciphertext, nil)
}

// --- LoadAndConsumeConfig ---

// LoadAndConsumeConfig loads config, preferring the plaintext JSON file.
// If jsonPath exists it is read, encrypted to datPath, and deleted.
// Otherwise the encrypted datPath is read. Returns ErrConfigNotFound if
// neither exists.
func LoadAndConsumeConfig(jsonPath, datPath string) (*Config, error) {
	if _, err := os.Stat(jsonPath); err == nil {
		cfg, err := LoadConfig(jsonPath)
		if err != nil {
			return nil, err
		}
		data, err := json.Marshal(cfg)
		if err != nil {
			return nil, fmt.Errorf("marshal config: %w", err)
		}
		enc, err := EncryptConfig(data)
		if err != nil {
			return nil, fmt.Errorf("encrypt config: %w", err)
		}
		if err := os.WriteFile(datPath, enc, 0644); err != nil {
			return nil, fmt.Errorf("write encrypted config: %w", err)
		}
		if err := os.Remove(jsonPath); err != nil {
			return nil, fmt.Errorf("remove plaintext config: %w", err)
		}
		return cfg, nil
	}

	enc, err := os.ReadFile(datPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, ErrConfigNotFound
		}
		return nil, fmt.Errorf("read encrypted config: %w", err)
	}
	plain, err := decryptConfig(enc)
	if err != nil {
		return nil, fmt.Errorf("decrypt config: %w", err)
	}
	var cfg Config
	if err := json.Unmarshal(plain, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cfg.applyDefaults()
	return &cfg, nil
}
