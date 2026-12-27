package modelcenter

import (
	"bytes"
	"encoding/base64"
	"testing"

	"agent-365/backend/internal/config"
)

func newTestAESGCM(t *testing.T) *AESGCM {
	t.Helper()

	key := bytes.Repeat([]byte{0x42}, 32)

	g, err := NewAESGCM(key)
	if err != nil {
		t.Fatalf("NewAESGCM() error = %v", err)
	}

	return g
}

func TestNewAESGCMRejectsInvalidKeyLength(t *testing.T) {
	tests := []struct {
		name string
		key  []byte
	}{
		{name: "empty key", key: nil},
		{name: "16 byte key", key: make([]byte, 16)},
		{name: "24 byte key", key: make([]byte, 24)},
		{name: "31 byte key", key: make([]byte, 31)},
		{name: "33 byte key", key: make([]byte, 33)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewAESGCM(tt.key)
			if err == nil {
				t.Fatal("expected invalid key length error")
			}
		})
	}
}

func TestNewAESGCMFromConfig(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)

	tests := []struct {
		name    string
		config  config.SecurityConfig
		wantErr bool
	}{
		{
			name: "valid base64 key",
			config: config.SecurityConfig{
				EncryptionKey: base64.StdEncoding.EncodeToString(key),
			},
		},
		{
			name:    "missing key",
			config:  config.SecurityConfig{},
			wantErr: true,
		},
		{
			name: "invalid base64",
			config: config.SecurityConfig{
				EncryptionKey: "not-valid-base64!!!",
			},
			wantErr: true,
		},
		{
			name: "decoded key has invalid length",
			config: config.SecurityConfig{
				EncryptionKey: base64.StdEncoding.EncodeToString([]byte("short")),
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := NewAESGCMFromConfig(tt.config)

			if (err != nil) != tt.wantErr {
				t.Fatalf("NewAESGCMFromConfig() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestAESGCMEncryptDecrypt(t *testing.T) {
	g := newTestAESGCM(t)

	const (
		tenantID  = uint64(1001)
		plaintext = "super-secret-token"
	)

	encrypted, err := g.Encrypt(tenantID, plaintext)
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	if encrypted == "" {
		t.Fatal("Encrypt() returned empty ciphertext")
	}

	decrypted, err := g.Decrypt(tenantID, encrypted)
	if err != nil {
		t.Fatalf("Decrypt() error = %v", err)
	}

	if decrypted != plaintext {
		t.Fatalf("Decrypt() = %q, want %q", decrypted, plaintext)
	}
}

func TestAESGCMEncryptUsesRandomNonce(t *testing.T) {
	g := newTestAESGCM(t)

	const (
		tenantID  = uint64(1001)
		plaintext = "same-plaintext"
	)

	first, err := g.Encrypt(tenantID, plaintext)
	if err != nil {
		t.Fatalf("first Encrypt() error = %v", err)
	}

	second, err := g.Encrypt(tenantID, plaintext)
	if err != nil {
		t.Fatalf("second Encrypt() error = %v", err)
	}

	if first == second {
		t.Fatal("expected different ciphertexts for repeated encryption")
	}

	firstPlaintext, err := g.Decrypt(tenantID, first)
	if err != nil {
		t.Fatalf("decrypt first ciphertext: %v", err)
	}

	secondPlaintext, err := g.Decrypt(tenantID, second)
	if err != nil {
		t.Fatalf("decrypt second ciphertext: %v", err)
	}

	if firstPlaintext != plaintext || secondPlaintext != plaintext {
		t.Fatal("repeated encryption did not preserve plaintext")
	}
}

func TestAESGCMRejectsCrossTenantDecryption(t *testing.T) {
	g := newTestAESGCM(t)

	encrypted, err := g.Encrypt(1001, "tenant-secret")
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	_, err = g.Decrypt(1002, encrypted)
	if err == nil {
		t.Fatal("expected cross-tenant decryption to fail")
	}
}

func TestAESGCMRejectsTamperedCiphertext(t *testing.T) {
	g := newTestAESGCM(t)

	encrypted, err := g.Encrypt(1001, "tenant-secret")
	if err != nil {
		t.Fatalf("Encrypt() error = %v", err)
	}

	data, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		t.Fatalf("decode ciphertext: %v", err)
	}

	// 修改密文部分，保留 nonce。
	nonceSize := g.aead.NonceSize()
	if len(data) <= nonceSize {
		t.Fatal("ciphertext is unexpectedly short")
	}

	data[nonceSize] ^= 0x01
	tampered := base64.StdEncoding.EncodeToString(data)

	_, err = g.Decrypt(1001, tampered)
	if err == nil {
		t.Fatal("expected tampered ciphertext to fail authentication")
	}
}

func TestAESGCMRejectsInvalidCiphertext(t *testing.T) {
	g := newTestAESGCM(t)

	tests := []struct {
		name      string
		encrypted string
	}{
		{
			name:      "invalid base64",
			encrypted: "not-valid-base64!!!",
		},
		{
			name:      "empty ciphertext",
			encrypted: "",
		},
		{
			name:      "short ciphertext",
			encrypted: base64.StdEncoding.EncodeToString([]byte{1, 2, 3}),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := g.Decrypt(1001, tt.encrypted)
			if err == nil {
				t.Fatal("expected invalid ciphertext error")
			}
		})
	}
}
