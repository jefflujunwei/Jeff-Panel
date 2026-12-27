package secretseal

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sun-panel/global"
	"sync"
)

const (
	keyFilePrefix    = "jeff-seal-v1:"
	cipherTextPrefix = "seal-v1:"
	keySizeBytes     = 32
)

var (
	mu           sync.Mutex
	cachedKey    []byte
	cachedPath   string
	customKeyDir string
)

// SetKeyDirForTest overrides the directory storing secret.seal.key during tests.
// Passing an empty string restores default resolution based on global.DataDir.
func SetKeyDirForTest(dir string) {
	mu.Lock()
	defer mu.Unlock()
	customKeyDir = strings.TrimSpace(dir)
	cachedKey = nil
	cachedPath = ""
}

func resolveKeyFilePath() string {
	if customKeyDir != "" {
		return filepath.Join(customKeyDir, "secret.seal.key")
	}
	baseDir := strings.TrimSpace(global.DataDir)
	if baseDir == "" {
		baseDir = "."
	}
	return filepath.Join(baseDir, "runtime", "secret.seal.key")
}

func loadOrCreateMasterKey() ([]byte, error) {
	mu.Lock()
	defer mu.Unlock()

	keyPath := resolveKeyFilePath()
	if len(cachedKey) == keySizeBytes && cachedPath == keyPath {
		cp := make([]byte, keySizeBytes)
		copy(cp, cachedKey)
		return cp, nil
	}

	raw, err := os.ReadFile(keyPath)
	if err == nil {
		key, parseErr := parseKeyFile(raw)
		if parseErr != nil {
			return nil, fmt.Errorf("invalid seal key file %s: %w", keyPath, parseErr)
		}
		cachedKey = key
		cachedPath = keyPath
		cp := make([]byte, keySizeBytes)
		copy(cp, key)
		return cp, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read seal key file %s: %w", keyPath, err)
	}

	if mkErr := os.MkdirAll(filepath.Dir(keyPath), 0o700); mkErr != nil {
		return nil, fmt.Errorf("create seal key dir: %w", mkErr)
	}

	key := make([]byte, keySizeBytes)
	if _, rErr := io.ReadFull(rand.Reader, key); rErr != nil {
		return nil, fmt.Errorf("generate seal key: %w", rErr)
	}
	encoded := keyFilePrefix + base64.RawURLEncoding.EncodeToString(key) + "\n"

	tmpFile, tErr := os.CreateTemp(filepath.Dir(keyPath), ".secret.seal.key.tmp.*")
	if tErr != nil {
		return nil, fmt.Errorf("create temp seal key: %w", tErr)
	}
	tmpPath := tmpFile.Name()
	if _, wErr := tmpFile.WriteString(encoded); wErr != nil {
		_ = tmpFile.Close()
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("write temp seal key: %w", wErr)
	}
	_ = tmpFile.Chmod(0o600)
	if cErr := tmpFile.Close(); cErr != nil {
		_ = os.Remove(tmpPath)
		return nil, fmt.Errorf("close temp seal key: %w", cErr)
	}
	if rErr := os.Rename(tmpPath, keyPath); rErr != nil {
		_ = os.Remove(tmpPath)
		// Handle concurrent creation race gracefully by re-reading.
		if retryRaw, retryErr := os.ReadFile(keyPath); retryErr == nil {
			if retryKey, parseErr := parseKeyFile(retryRaw); parseErr == nil {
				cachedKey = retryKey
				cachedPath = keyPath
				cp := make([]byte, keySizeBytes)
				copy(cp, retryKey)
				return cp, nil
			}
		}
		return nil, fmt.Errorf("persist seal key: %w", rErr)
	}
	_ = os.Chmod(keyPath, 0o600)

	cachedKey = key
	cachedPath = keyPath
	cp := make([]byte, keySizeBytes)
	copy(cp, key)
	return cp, nil
}

func parseKeyFile(raw []byte) ([]byte, error) {
	s := strings.TrimSpace(string(raw))
	if !strings.HasPrefix(s, keyFilePrefix) {
		return nil, errors.New("missing key prefix")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, keyFilePrefix))
	if err != nil {
		return nil, err
	}
	if len(decoded) != keySizeBytes {
		return nil, fmt.Errorf("unexpected key length %d", len(decoded))
	}
	return decoded, nil
}

func deriveSubkey(master []byte, purpose string) []byte {
	h := sha256.New()
	h.Write([]byte("jeff-board-seal-v1|"))
	h.Write([]byte(strings.TrimSpace(purpose)))
	h.Write([]byte("|"))
	h.Write(master)
	return h.Sum(nil)
}

// SealWithAAD encrypts plaintext with AES-256-GCM under a purpose-derived subkey bound to aad.
func SealWithAAD(purpose, aad, plaintext string) (string, error) {
	if strings.TrimSpace(purpose) == "" {
		return "", errors.New("seal purpose is required")
	}
	if plaintext == "" {
		return "", errors.New("plaintext is empty")
	}
	master, err := loadOrCreateMasterKey()
	if err != nil {
		return "", err
	}
	subkey := deriveSubkey(master, purpose)
	block, err := aes.NewCipher(subkey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), []byte(aad))
	return cipherTextPrefix + base64.RawURLEncoding.EncodeToString(sealed), nil
}

// UnsealWithAAD decrypts ciphertext sealed by SealWithAAD and verifies the purpose and aad.
func UnsealWithAAD(purpose, aad, sealed string) (string, error) {
	if strings.TrimSpace(purpose) == "" {
		return "", errors.New("seal purpose is required")
	}
	s := strings.TrimSpace(sealed)
	if !strings.HasPrefix(s, cipherTextPrefix) {
		return "", errors.New("invalid sealed payload format")
	}
	raw, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(s, cipherTextPrefix))
	if err != nil {
		return "", fmt.Errorf("decode sealed payload: %w", err)
	}
	master, err := loadOrCreateMasterKey()
	if err != nil {
		return "", err
	}
	subkey := deriveSubkey(master, purpose)
	block, err := aes.NewCipher(subkey)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonceSize := gcm.NonceSize()
	if len(raw) <= nonceSize {
		return "", errors.New("sealed payload too short")
	}
	nonce, ciphertext := raw[:nonceSize], raw[nonceSize:]
	plain, err := gcm.Open(nil, nonce, ciphertext, []byte(aad))
	if err != nil {
		return "", errors.New("unseal authentication failed")
	}
	return string(plain), nil
}

// MaskSecret derives safe display prefix and suffix tokens from a secret without leaking its middle bytes.
func MaskSecret(secret string) (prefix, suffix string) {
	s := strings.TrimSpace(secret)
	n := len(s)
	if n == 0 {
		return "", ""
	}
	if n <= 8 {
		if n <= 2 {
			return s[:1], ""
		}
		return s[:2], s[n-2:]
	}
	prefLen := 8
	if n < 14 {
		prefLen = 4
	}
	return s[:prefLen], s[n-4:]
}
