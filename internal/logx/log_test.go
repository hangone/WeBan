package logx

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanOldRemovesAccountSubdirLogs(t *testing.T) {
	root := t.TempDir()
	accountDir := filepath.Join(root, "alice")
	if err := os.MkdirAll(accountDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldFile := filepath.Join(accountDir, "weban-20260101-000000.log")
	newFile := filepath.Join(accountDir, "weban-20990101-000000.log")
	otherFile := filepath.Join(accountDir, "keep.txt")
	for _, path := range []string{oldFile, newFile, otherFile} {
		if err := os.WriteFile(path, []byte("log"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	oldTime := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(oldFile, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(otherFile, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}
	cleanOld(root)
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("old account log still exists: %v", err)
	}
	for _, path := range []string{newFile, otherFile} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("unexpected removal of %s: %v", path, err)
		}
	}
}
