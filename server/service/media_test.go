package service

import (
	"os"
	"path/filepath"
	"testing"
)

func TestMediaWritePreservesExistingFile(t *testing.T) {
	directory := t.TempDir()
	path := filepath.Join(directory, "existing.jpg")
	if err := os.WriteFile(path, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	media := &Media{directory: directory}
	if err := media.write("existing.jpg", []byte("replacement")); err == nil {
		t.Fatal("expected exclusive creation to fail")
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "original" {
		t.Fatalf("existing file changed: %q, %v", data, err)
	}
}
