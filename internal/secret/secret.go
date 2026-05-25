package secret

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/ops/runtime/internal/state"
	"github.com/ops/runtime/internal/types"
)

type Manager struct {
	store *state.Store
	key   []byte
}

func NewManager(store *state.Store, keyFile string) (*Manager, error) {
	key, err := loadOrCreateKey(keyFile)
	if err != nil {
		return nil, fmt.Errorf("secret key setup: %w", err)
	}
	return &Manager{store: store, key: key}, nil
}

func (m *Manager) Create(ctx context.Context, app *types.App, env *types.Environment, name, value string) (*types.Secret, error) {
	encrypted, err := m.encrypt([]byte(value))
	if err != nil {
		return nil, fmt.Errorf("encrypt secret: %w", err)
	}
	sec := &types.Secret{
		AppID:           app.ID,
		AppName:         app.Name,
		EnvironmentID:   env.ID,
		EnvironmentName: env.Name,
		Name:            name,
	}
	if err := m.store.CreateSecret(ctx, sec, encrypted); err != nil {
		return nil, err
	}
	return sec, nil
}

func (m *Manager) Get(ctx context.Context, appID, envID, name string) (*types.SecretValue, error) {
	sec, encrypted, err := m.store.GetSecret(ctx, appID, envID, name)
	if err != nil {
		return nil, err
	}
	value, err := m.decrypt(encrypted)
	if err != nil {
		return nil, fmt.Errorf("decrypt secret: %w", err)
	}
	return &types.SecretValue{
		Secret: *sec,
		Value:  string(value),
	}, nil
}

func (m *Manager) ResolveForApp(ctx context.Context, appID, envID string) (map[string]string, error) {
	secrets, err := m.store.ListSecrets(ctx, appID, envID)
	if err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for _, sec := range secrets {
		_, encrypted, err := m.store.GetSecret(ctx, appID, envID, sec.Name)
		if err != nil {
			continue
		}
		value, err := m.decrypt(encrypted)
		if err != nil {
			continue
		}
		result[sec.Name] = string(value)
	}
	return result, nil
}

func (m *Manager) encrypt(plaintext []byte) ([]byte, error) {
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate nonce: %w", err)
	}
	block, err := aes.NewCipher(m.key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}
	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}
	ciphertext := aesgcm.Seal(nil, nonce, plaintext, nil)
	return append(nonce, ciphertext...), nil
}

func (m *Manager) decrypt(data []byte) ([]byte, error) {
	if len(data) < 12 {
		return nil, fmt.Errorf("ciphertext too short")
	}
	nonce, ciphertext := data[:12], data[12:]
	block, err := aes.NewCipher(m.key)
	if err != nil {
		return nil, fmt.Errorf("create cipher: %w", err)
	}
	aesgcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("create gcm: %w", err)
	}
	plaintext, err := aesgcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return nil, fmt.Errorf("decrypt: %w", err)
	}
	return plaintext, nil
}

func loadOrCreateKey(keyFile string) ([]byte, error) {
	if err := os.MkdirAll(filepath.Dir(keyFile), 0700); err != nil {
		return nil, err
	}
	if data, err := os.ReadFile(keyFile); err == nil {
		return hex.DecodeString(string(data))
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("generate key: %w", err)
	}
	encoded := hex.EncodeToString(key)
	if err := os.WriteFile(keyFile, []byte(encoded), 0600); err != nil {
		return nil, fmt.Errorf("write key file: %w", err)
	}
	return key, nil
}


