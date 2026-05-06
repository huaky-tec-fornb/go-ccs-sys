package internal

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// --- Match ---

func TestMatch_Exact(t *testing.T) {
	if !Match([]byte("hello"), "hello") {
		t.Error("exact match should succeed")
	}
	if !Match([]byte{0xAA, 0x02, 0x01}, string([]byte{0xAA, 0x02, 0x01})) {
		t.Error("binary exact match should succeed")
	}
}

func TestMatch_Mismatch(t *testing.T) {
	if Match([]byte("hello"), "hellO") {
		t.Error("case mismatch should fail")
	}
	if Match([]byte("hello"), "hello!") {
		t.Error("longer match string should fail")
	}
	if Match([]byte("hello!"), "hello") {
		t.Error("longer input should fail")
	}
}

func TestMatch_Empty(t *testing.T) {
	if !Match([]byte{}, "") {
		t.Error("empty matches empty")
	}
	if Match([]byte{}, "x") {
		t.Error("empty does not match non-empty")
	}
	if Match([]byte("x"), "") {
		t.Error("non-empty does not match empty")
	}
}

// --- DecodeString ---

func TestDecodeString_Plain(t *testing.T) {
	b, err := DecodeString("hello")
	if err != nil {
		t.Fatal(err)
	}
	if string(b) != "hello" {
		t.Errorf("expected 'hello', got %q", b)
	}
}

func TestDecodeString_Hex(t *testing.T) {
	b, err := DecodeString("hex:AA0201")
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 3 || b[0] != 0xAA || b[1] != 0x02 || b[2] != 0x01 {
		t.Errorf("expected [AA 02 01], got %x", b)
	}
}

func TestDecodeString_HexWithSpaces(t *testing.T) {
	b, err := DecodeString("hex:AA 02 01")
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 3 || b[0] != 0xAA || b[1] != 0x02 || b[2] != 0x01 {
		t.Errorf("expected [AA 02 01], got %x", b)
	}
}

func TestDecodeString_HexMalformed(t *testing.T) {
	_, err := DecodeString("hex:ZZ")
	if err == nil {
		t.Error("malformed hex should error")
	}
}

func TestDecodeString_Empty(t *testing.T) {
	b, err := DecodeString("")
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 0 {
		t.Error("empty should return empty bytes")
	}
}

func TestDecodeString_HexEmpty(t *testing.T) {
	b, err := DecodeString("hex:")
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 0 {
		t.Error("empty hex should return empty bytes")
	}
}

func TestDecodeString_LowercaseHex(t *testing.T) {
	b, err := DecodeString("hex:ff2eaab1b7ff")
	if err != nil {
		t.Fatal(err)
	}
	if b[0] != 0xFF || b[1] != 0x2E {
		t.Errorf("lowercase hex should decode correctly, got %x", b)
	}
}

// --- BytesToHex ---

func TestBytesToHex_Empty(t *testing.T) {
	if s := BytesToHex([]byte{}); s != "" {
		t.Errorf("expected empty string, got %q", s)
	}
}

func TestBytesToHex_Single(t *testing.T) {
	if s := BytesToHex([]byte{0xAB}); s != "AB" {
		t.Errorf("expected 'AB', got %q", s)
	}
}

func TestBytesToHex_Multiple(t *testing.T) {
	s := BytesToHex([]byte{0xAA, 0x02, 0x01})
	if s != "AA 02 01" {
		t.Errorf("expected 'AA 02 01', got %q", s)
	}
}

func TestBytesToHex_FullByte(t *testing.T) {
	s := BytesToHex([]byte{0x00, 0xFF, 0x7F})
	if s != "00 FF 7F" {
		t.Errorf("expected '00 FF 7F', got %q", s)
	}
}

// --- BuildMagicPacket ---

func TestBuildMagicPacket_Valid(t *testing.T) {
	p, err := BuildMagicPacket("AA:BB:CC:DD:EE:FF")
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 102 {
		t.Errorf("expected 102 bytes, got %d", len(p))
	}
	// First 6 bytes must be 0xFF
	for i := 0; i < 6; i++ {
		if p[i] != 0xFF {
			t.Errorf("byte %d should be 0xFF, got 0x%02X", i, p[i])
		}
	}
	// Bytes 6-11 should be the MAC
	exp := []byte{0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF}
	for i := 0; i < 6; i++ {
		if p[6+i] != exp[i] {
			t.Errorf("byte %d should be 0x%02X, got 0x%02X", 6+i, exp[i], p[6+i])
		}
	}
	// Bytes 12-17 should also be the MAC (second repetition)
	for i := 0; i < 6; i++ {
		if p[12+i] != exp[i] {
			t.Errorf("byte %d should be 0x%02X, got 0x%02X", 12+i, exp[i], p[12+i])
		}
	}
}

func TestBuildMagicPacket_InvalidMAC(t *testing.T) {
	_, err := BuildMagicPacket("not-a-mac")
	if err == nil {
		t.Error("expected error for invalid MAC")
	}
}

func TestBuildMagicPacket_DashFormat(t *testing.T) {
	p, err := BuildMagicPacket("aa-bb-cc-dd-ee-ff")
	if err != nil {
		t.Fatal(err)
	}
	if len(p) != 102 {
		t.Errorf("expected 102 bytes, got %d", len(p))
	}
}

// --- Config: Validate ---

func TestConfigValidate_Empty(t *testing.T) {
	cfg := &Config{}
	if err := cfg.Validate(); err != nil {
		t.Errorf("empty config should be valid, got: %v", err)
	}
}

func TestConfigValidate_RuleMissingMatch(t *testing.T) {
	cfg := &Config{
		Rules: []Rule{{Type: "tcp", IP: "1.2.3.4", Port: 80, Data: "x"}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for missing match")
	}
}

func TestConfigValidate_RuleInvalidType(t *testing.T) {
	cfg := &Config{
		Rules: []Rule{{Match: "x", Type: "http", IP: "1.2.3.4", Port: 80, Data: "x"}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for invalid type")
	}
}

func TestConfigValidate_RuleMissingIP(t *testing.T) {
	cfg := &Config{
		Rules: []Rule{{Match: "x", Type: "tcp", Port: 80, Data: "x"}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for missing IP")
	}
}

func TestConfigValidate_RuleInvalidPort(t *testing.T) {
	cfg := &Config{
		Rules: []Rule{{Match: "x", Type: "tcp", IP: "1.2.3.4", Port: 0, Data: "x"}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for port 0")
	}
	cfg.Rules[0].Port = 65536
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for port 65536")
	}
}

func TestConfigValidate_RuleInvalidData(t *testing.T) {
	cfg := &Config{
		Rules: []Rule{{Match: "x", Type: "tcp", IP: "1.2.3.4", Port: 80, Data: "hex:ZZ"}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for invalid hex data")
	}
}

func TestConfigValidate_ValidRule(t *testing.T) {
	cfg := &Config{
		Rules: []Rule{
			{Match: "x", Type: "tcp", IP: "1.2.3.4", Port: 80, Data: "hello"},
			{Match: "y", Type: "udp", IP: "5.6.7.8", Port: 9999, Data: "hex:AA0201"},
		},
	}
	if err := cfg.Validate(); err != nil {
		t.Errorf("valid rules should pass, got: %v", err)
	}
}

func TestConfigValidate_SceneMissingMatch(t *testing.T) {
	cfg := &Config{
		Scenes: []Scene{{Steps: []SceneStep{{Type: "wait", MS: 100}}}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for scene missing match")
	}
}

func TestConfigValidate_SceneEmptySteps(t *testing.T) {
	cfg := &Config{
		Scenes: []Scene{{Match: "x"}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for scene with empty steps")
	}
}

func TestConfigValidate_SceneStepWOLMissingMAC(t *testing.T) {
	cfg := &Config{
		Scenes: []Scene{{Match: "x", Steps: []SceneStep{{Type: "wol"}}}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for WOL step missing MAC")
	}
}

func TestConfigValidate_SceneStepWaitMissingMS(t *testing.T) {
	cfg := &Config{
		Scenes: []Scene{{Match: "x", Steps: []SceneStep{{Type: "wait"}}}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for wait step with ms <= 0")
	}
}

func TestConfigValidate_SceneStepInvalidType(t *testing.T) {
	cfg := &Config{
		Scenes: []Scene{{Match: "x", Steps: []SceneStep{{Type: "unknown"}}}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for unknown step type")
	}
}

func TestConfigValidate_SceneStepTCPMissingIP(t *testing.T) {
	cfg := &Config{
		Scenes: []Scene{{Match: "x", Steps: []SceneStep{{Type: "tcp", Port: 80, Data: "x"}}}},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for TCP step missing IP")
	}
}

func TestConfigValidate_ListenPortsOutOfRange(t *testing.T) {
	cfg := &Config{
		Listen: &ListenConfig{UDPPort: -1},
	}
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for negative udp_port")
	}
	cfg.Listen.UDPPort = 65536
	if err := cfg.Validate(); err == nil {
		t.Error("expected error for udp_port > 65535")
	}
}

// --- Config: applyDefaults ---

func TestApplyDefaults_FillsMissing(t *testing.T) {
	cfg := &Config{}
	cfg.applyDefaults()
	if cfg.Listen == nil {
		t.Fatal("listen should not be nil")
	}
	if cfg.Listen.UDPPort != 7788 {
		t.Errorf("default udp_port = %d, want 7788", cfg.Listen.UDPPort)
	}
}

func TestApplyDefaults_PreservesSetPorts(t *testing.T) {
	cfg := &Config{Listen: &ListenConfig{UDPPort: 5678}}
	cfg.applyDefaults()
	if cfg.Listen.UDPPort != 5678 {
		t.Error("udp_port should be preserved")
	}
}

// --- Config: Load / Save round-trip ---

func TestLoadSave_RoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	cfg := DefaultConfig()
	cfg.Rules = append(cfg.Rules, Rule{Match: "test", Type: "tcp", IP: "192.168.1.1", Port: 8080, Data: "hello"})

	if err := SaveConfig(path, cfg); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadConfig(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Rules) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(loaded.Rules))
	}
	if loaded.Rules[0].Match != "test" {
		t.Errorf("expected match 'test', got %q", loaded.Rules[0].Match)
	}
}

func TestLoadConfig_NotFound(t *testing.T) {
	dir := t.TempDir()
	_, err := LoadConfig(filepath.Join(dir, "nonexistent.json"))
	if err != ErrConfigNotFound {
		t.Errorf("expected ErrConfigNotFound, got %v", err)
	}
}

func TestLoadConfig_InvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	os.WriteFile(path, []byte("{bad json}"), 0644)
	_, err := LoadConfig(path)
	if err == nil {
		t.Error("expected parse error")
	}
}

// --- Config: atomic get/set ---

func TestAtomicConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Listen.UDPPort = 9999
	SetConfig(cfg)

	got := GetConfig()
	if got == nil {
		t.Fatal("expected non-nil config")
	}
	if got.Listen.UDPPort != 9999 {
		t.Errorf("expected 9999, got %d", got.Listen.UDPPort)
	}
}

// --- DefaultConfig ---

func TestDefaultConfig_Defaults(t *testing.T) {
	cfg := DefaultConfig()
	if cfg.Listen.UDPPort != 7788 {
		t.Errorf("default udp_port = %d", cfg.Listen.UDPPort)
	}
	if len(cfg.Rules) != 0 {
		t.Error("default rules should be empty")
	}
	if len(cfg.Scenes) != 0 {
		t.Error("default scenes should be empty")
	}
}

// --- Encrypt / Decrypt round-trip ---

func TestEncryptDecryptRoundTrip(t *testing.T) {
	plain := []byte(`{"listen":{"udp_port":7788},"rules":[{"match":"x","type":"tcp","ip":"1.2.3.4","port":80,"data":"hello"}]}`)
	enc, err := EncryptConfig(plain)
	if err != nil {
		t.Fatal(err)
	}
	if len(enc) <= 12 {
		t.Error("encrypted data too short")
	}
	if string(enc) == string(plain) {
		t.Error("encrypted data should differ from plaintext")
	}

	dec, err := decryptConfig(enc)
	if err != nil {
		t.Fatal(err)
	}
	if string(dec) != string(plain) {
		t.Errorf("round-trip mismatch:\n  got:  %s\n  want: %s", dec, plain)
	}
}

func TestEncryptDecrypt_Tampered(t *testing.T) {
	plain := []byte("some config data")
	enc, err := EncryptConfig(plain)
	if err != nil {
		t.Fatal(err)
	}
	enc[12] ^= 0x01
	_, err = decryptConfig(enc)
	if err == nil {
		t.Error("tampered ciphertext should fail decryption")
	}
}

// --- LoadAndConsumeConfig ---

func TestLoadAndConsumeConfig_JSONConsumed(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	datPath := filepath.Join(dir, "config.dat")

	cfg := DefaultConfig()
	cfg.Rules = append(cfg.Rules, Rule{Match: "test", Type: "udp", IP: "10.0.0.1", Port: 9999, Data: "hello"})
	if err := SaveConfig(jsonPath, cfg); err != nil {
		t.Fatal(err)
	}

	loaded, err := LoadAndConsumeConfig(jsonPath, datPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Rules) != 1 || loaded.Rules[0].Match != "test" {
		t.Error("config not loaded correctly")
	}

	if _, err := os.Stat(jsonPath); !os.IsNotExist(err) {
		t.Error("jsonPath should be deleted after loading")
	}
	if _, err := os.Stat(datPath); os.IsNotExist(err) {
		t.Error("datPath should be created")
	}
}

func TestLoadAndConsumeConfig_DatFallback(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	datPath := filepath.Join(dir, "config.dat")

	cfg := DefaultConfig()
	cfg.Listen.UDPPort = 5555
	data, _ := json.Marshal(cfg)
	enc, err := EncryptConfig(data)
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(datPath, enc, 0644)

	loaded, err := LoadAndConsumeConfig(jsonPath, datPath)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.Listen.UDPPort != 5555 {
		t.Errorf("expected UDP port 5555, got %d", loaded.Listen.UDPPort)
	}
}

func TestLoadAndConsumeConfig_NotFound(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "no.json")
	datPath := filepath.Join(dir, "no.dat")
	_, err := LoadAndConsumeConfig(jsonPath, datPath)
	if err != ErrConfigNotFound {
		t.Errorf("expected ErrConfigNotFound, got %v", err)
	}
}

func TestLoadAndConsumeConfig_InvalidDat(t *testing.T) {
	dir := t.TempDir()
	jsonPath := filepath.Join(dir, "config.json")
	datPath := filepath.Join(dir, "config.dat")
	os.WriteFile(datPath, []byte("garbage"), 0644)
	_, err := LoadAndConsumeConfig(jsonPath, datPath)
	if err == nil {
		t.Error("expected error for corrupted dat file")
	}
}
