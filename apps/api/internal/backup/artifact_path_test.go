package backup

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/google/uuid"
)

func TestArtifactPathContainment(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "not-an-artifact")
	if err := os.WriteFile(outside, nil, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{root, outside, filepath.Join(root, "..", "unrelated"), link} {
		if _, err := resolveArtifactPath(root, path); err == nil {
			t.Errorf("accepted %q", path)
		}
	}
	legacy := filepath.Join(root, "old name é_20260101_000000.sql")
	if err := os.WriteFile(legacy, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if path, err := resolveArtifactPath(root, legacy); err != nil || path != legacy {
		t.Fatalf("legacy artifact = %q, %v", path, err)
	}
	id := uuid.New()
	if name := backupFilename("postgresql", id); name != id.String()+".sql.gz" {
		t.Fatalf("opaque name = %q", name)
	}
}

type artifactDownloadFunc func(context.Context, string, string) error

func (f artifactDownloadFunc) DownloadFile(ctx context.Context, key, path string) error {
	return f(ctx, key, path)
}

func TestConcurrentArtifactDownloads(t *testing.T) {
	store := artifactDownloadFunc(func(_ context.Context, key, path string) error {
		return os.WriteFile(path, []byte(key), 0600)
	})
	var wg sync.WaitGroup
	paths := make([]string, 2)
	for i := range paths {
		wg.Go(func() {
			path, temporary, err := downloadArtifact(t.Context(), store, "same-key", "same.sql")
			if err != nil || !temporary {
				t.Errorf("download: %t, %v", temporary, err)
				return
			}
			paths[i] = path
		})
	}
	wg.Wait()
	if paths[0] == "" || paths[1] == "" {
		t.Fatal("missing downloads")
	}
	defer removeTemporaryArtifact(paths[1])
	removeTemporaryArtifact(paths[0])
	if data, err := os.ReadFile(paths[1]); err != nil || string(data) != "same-key" {
		t.Fatalf("second reader's artifact was affected: %q, %v", data, err)
	}
}
