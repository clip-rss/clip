package runtime

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/clip-rss/clip/internal/secret"
)

func TestServicesPreservesExistingCredentialKey(t *testing.T) {
	root := t.TempDir()
	p := Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")}
	keyPath := filepath.Join(root, secret.KeyFileName)
	legacy, err := secret.NewCipher(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	token, err := legacy.Encrypt("fixture credential")
	if err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		s, err := OpenServices(p)
		if err != nil {
			t.Fatal(err)
		}
		if s.CredentialError != nil {
			t.Fatal(s.CredentialError)
		}
		plain, err := s.Cipher.Decrypt(token)
		if err != nil || plain != "fixture credential" {
			t.Fatal("legacy credential did not survive runtime open")
		}
		if err := s.Close(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	after, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("existing key was rewritten")
	}
}

func TestCredentialFailureDoesNotDisableFeeds(t *testing.T) {
	root := t.TempDir()
	p := Paths{Root: root, Database: filepath.Join(root, "clip.db"), Fonts: filepath.Join(root, "fonts"), Logs: filepath.Join(root, "logs")}
	if err := os.Mkdir(filepath.Join(root, secret.KeyFileName), 0700); err != nil {
		t.Fatal(err)
	}
	s, err := OpenServices(p)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close(context.Background())
	if s.Cipher != nil || s.CredentialError == nil {
		t.Fatal("credential failure was not exposed")
	}
	if _, err := s.API().Feeds(); err != nil {
		t.Fatal("credential failure disabled feed access:", err)
	}
}
