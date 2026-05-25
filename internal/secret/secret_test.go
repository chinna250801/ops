package secret

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/ops/runtime/internal/state"
	"github.com/ops/runtime/internal/types"
)

func TestManager(t *testing.T) {
	dir, err := os.MkdirTemp("", "ops-secret-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)

	dbPath := filepath.Join(dir, "test.db")
	keyPath := filepath.Join(dir, "secret.key")

	store, err := state.New(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	mgr, err := NewManager(store, keyPath)
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	store.CreateApp(ctx, &types.App{Name: "testapp"})
	app, _ := store.GetApp(ctx, "testapp")
	env, _ := store.GetEnvironment(ctx, "production")

	t.Run("CreateAndGet", func(t *testing.T) {
		sec, err := mgr.Create(ctx, app, env, "DB_PASSWORD", "supersecret")
		if err != nil {
			t.Fatal(err)
		}
		if sec.Name != "DB_PASSWORD" {
			t.Fatalf("expected DB_PASSWORD, got %s", sec.Name)
		}

		sv, err := mgr.Get(ctx, app.ID, env.ID, "DB_PASSWORD")
		if err != nil {
			t.Fatal(err)
		}
		if sv.Value != "supersecret" {
			t.Fatalf("expected 'supersecret', got %s", sv.Value)
		}
	})

	t.Run("DuplicateName", func(t *testing.T) {
		_, err := mgr.Create(ctx, app, env, "DB_PASSWORD", "newvalue")
		if err != types.ErrAlreadyExists {
			t.Fatalf("expected ErrAlreadyExists, got %v", err)
		}
	})

	t.Run("GetNotFound", func(t *testing.T) {
		_, err := mgr.Get(ctx, app.ID, env.ID, "NONEXISTENT")
		if err != types.ErrNotFound {
			t.Fatalf("expected ErrNotFound, got %v", err)
		}
	})

	t.Run("ResolveForApp", func(t *testing.T) {
		mgr.Create(ctx, app, env, "API_KEY", "key123")

		secrets, err := mgr.ResolveForApp(ctx, app.ID, env.ID)
		if err != nil {
			t.Fatal(err)
		}
		if secrets["DB_PASSWORD"] != "supersecret" {
			t.Fatalf("expected supersecret, got %s", secrets["DB_PASSWORD"])
		}
		if secrets["API_KEY"] != "key123" {
			t.Fatalf("expected key123, got %s", secrets["API_KEY"])
		}
	})

	t.Run("EncryptDecryptConsistency", func(t *testing.T) {
		values := []string{
			"",
			"a",
			"hello world",
			"p@ssw0rd!@#$%^&*()",
			`{"nested": {"json": "value"}}`,
			"a very long value that spans multiple aes blocks because aes blocks are 16 bytes each and this should be long enough to test that scenario properly",
		}

		for _, v := range values {
			encrypted, err := mgr.encrypt([]byte(v))
			if err != nil {
				t.Fatalf("encrypt failed for %q: %v", v, err)
			}

			decrypted, err := mgr.decrypt(encrypted)
			if err != nil {
				t.Fatalf("decrypt failed for %q: %v", v, err)
			}

			if string(decrypted) != v {
				t.Fatalf("roundtrip mismatch: expected %q, got %q", v, string(decrypted))
			}
		}
	})

	t.Run("EncryptedOutputIsDifferent", func(t *testing.T) {
		v1, _ := mgr.encrypt([]byte("samevalue"))
		v2, _ := mgr.encrypt([]byte("samevalue"))
		if len(v1) == len(v2) {
			equal := true
			for i := range v1 {
				if v1[i] != v2[i] {
					equal = false
					break
				}
			}
			if equal {
				t.Fatal("expected different ciphertexts due to random nonce")
			}
		}
	})

	t.Run("KeyAutoGeneration", func(t *testing.T) {
		keyPath2 := filepath.Join(dir, "secret2.key")
		mgr2, err := NewManager(store, keyPath2)
		if err != nil {
			t.Fatal(err)
		}
		if len(mgr2.key) != 32 {
			t.Fatalf("expected 32-byte key, got %d bytes", len(mgr2.key))
		}
		sec, _ := mgr2.Create(ctx, app, env, "AUTO_KEY_TEST", "testval")
		sv, _ := mgr2.Get(ctx, app.ID, env.ID, sec.Name)
		if sv.Value != "testval" {
			t.Fatalf("roundtrip with auto-generated key failed")
		}
	})

	t.Run("KeyReuse", func(t *testing.T) {
		mgrExisting, err := NewManager(store, keyPath)
		if err != nil {
			t.Fatal(err)
		}
		sv, err := mgrExisting.Get(ctx, app.ID, env.ID, "DB_PASSWORD")
		if err != nil {
			t.Fatal(err)
		}
		if sv.Value != "supersecret" {
			t.Fatalf("expected supersecret, got %s", sv.Value)
		}
	})

	t.Run("EnvironmentScoping", func(t *testing.T) {
		staging, _ := store.GetEnvironment(ctx, "staging")
		mgr.Create(ctx, app, staging, "DB_PASSWORD", "staging-secret")

		prodSV, _ := mgr.Get(ctx, app.ID, env.ID, "DB_PASSWORD")
		if prodSV.Value != "supersecret" {
			t.Fatalf("expected prod to still have supersecret, got %s", prodSV.Value)
		}

		stagingSV, _ := mgr.Get(ctx, app.ID, staging.ID, "DB_PASSWORD")
		if stagingSV.Value != "staging-secret" {
			t.Fatalf("expected staging-secret, got %s", stagingSV.Value)
		}
	})
}
