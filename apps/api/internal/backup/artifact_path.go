package backup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/google/uuid"
)

func backupFilename(dbType string, id uuid.UUID) string {
	extension := ".sql"
	switch dbType {
	case "postgresql":
		extension = ".sql.gz"
	case "mongodb":
		extension = ".archive"
	case "sqlite":
		extension = ".db"
	}
	return id.String() + extension
}

func relativeArtifactPath(root, path string) (string, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil || !filepath.IsLocal(rel) || rel == "." {
		return "", fmt.Errorf("backup path is outside the artifact directory")
	}
	return rel, nil
}

func resolveArtifactPath(root, path string) (string, error) {
	rel, err := relativeArtifactPath(root, path)
	if err != nil {
		return "", err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(filepath.Join(root, rel))
	if err != nil {
		return "", err
	}
	if _, err := relativeArtifactPath(root, resolved); err != nil {
		return "", err
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("backup artifact is not a regular file")
	}
	return resolved, nil
}

func (s *BackupService) removeArtifact(path string) error {
	rel, err := relativeArtifactPath(s.backupDir, path)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(s.backupDir)
	if err != nil {
		return err
	}
	defer root.Close()
	return root.Remove(rel)
}

type artifactDownloader interface {
	DownloadFile(context.Context, string, string) error
}

func downloadArtifact(ctx context.Context, store artifactDownloader, key, filename string) (string, bool, error) {
	dir, err := os.MkdirTemp("", "velld-s3-download-*")
	if err != nil {
		return "", false, err
	}
	if !filepath.IsLocal(filename) || filepath.Base(filename) != filename || filename == "." {
		filename = "backup"
	}
	path := filepath.Join(dir, filename)
	if err := store.DownloadFile(ctx, key, path); err != nil {
		os.RemoveAll(dir)
		return "", false, fmt.Errorf("failed to download backup from S3: %w", err)
	}
	return path, true, nil
}

func removeTemporaryArtifact(path string) {
	if err := os.RemoveAll(filepath.Dir(path)); err != nil {
		fmt.Printf("Warning: Failed to remove temporary backup %s: %v\n", path, err)
	}
}
