package modelcenter

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strconv"

	"agent-365/backend/internal/config"
)

type AESGCM struct {
	aead cipher.AEAD
}

func NewAESGCM(key []byte) (*AESGCM, error) {
	if len(key) != 32 {
		return nil, errors.New("AES-256 key must be exactly 32 bytes")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return &AESGCM{aead: aead}, nil
}

// 从 YAML 配置读取 AES-256 密钥
func NewAESGCMFromConfig(cfg config.SecurityConfig) (*AESGCM, error) {
	if cfg.EncryptionKey == "" {
		return nil, errors.New("security.encryption_key is required")
	}

	key, err := base64.StdEncoding.DecodeString(cfg.EncryptionKey)
	if err != nil {
		return nil, fmt.Errorf("decode AES encryption key: %w", err)
	}

	return NewAESGCM(key)
}

func (g *AESGCM) Encrypt(tenantID uint64, plaintext string) (string, error) {
	nonce := make([]byte, g.aead.NonceSize())

	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}

	aad := []byte(strconv.FormatUint(tenantID, 10))
	ciphertext := g.aead.Seal(nonce, nonce, []byte(plaintext), aad)

	return base64.StdEncoding.EncodeToString(ciphertext), nil
}

func (g *AESGCM) Decrypt(tenantID uint64, encoded string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return "", errors.New("invalid ciphertext")
	}

	nonceSize := g.aead.NonceSize()
	if len(data) < nonceSize {
		return "", errors.New("invalid ciphertext")
	}

	nonce := data[:nonceSize]
	ciphertext := data[nonceSize:]

	aad := []byte(strconv.FormatUint(tenantID, 10))

	plaintext, err := g.aead.Open(nil, nonce, ciphertext, aad)
	if err != nil {
		return "", errors.New("decrypt failed")
	}

	return string(plaintext), nil
}
