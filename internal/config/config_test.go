package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDataDirMovesOldFolder(t *testing.T) {
	base := t.TempDir()
	old := filepath.Join(base, oldAppName)
	if err := os.MkdirAll(old, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(old, "settings.json"), []byte(`{"state":"CA"}`), 0o644); err != nil {
		t.Fatal(err)
	}

	dir, err := dataDirIn(base)
	if err != nil {
		t.Fatal(err)
	}
	if dir != filepath.Join(base, AppName) {
		t.Fatalf("data dir = %s, want the new name", dir)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err != nil || string(b) != `{"state":"CA"}` {
		t.Fatalf("settings not moved: %q, %v", b, err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old folder still there: %v", err)
	}
}

func TestDataDirKeepsNewFolder(t *testing.T) {
	base := t.TempDir()
	for _, name := range []string{AppName, oldAppName} {
		if err := os.MkdirAll(filepath.Join(base, name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(base, name, "settings.json"), []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	dir, err := dataDirIn(base)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "settings.json")); string(b) != AppName {
		t.Fatalf("used %q, want the existing new folder", b)
	}
	if _, err := os.Stat(filepath.Join(base, oldAppName)); err != nil {
		t.Fatalf("old folder should be left alone: %v", err)
	}
}

func TestDataDirFresh(t *testing.T) {
	base := t.TempDir()
	dir, err := dataDirIn(base)
	if err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || filepath.Base(dir) != AppName {
		t.Fatalf("data dir %s not created: %v", dir, err)
	}
}
