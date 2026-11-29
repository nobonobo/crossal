//go:build !(js && wasm)

package utils

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadAsset(t *testing.T) {
	root := t.TempDir()
	assets := filepath.Join(root, "assets")
	if err := os.MkdirAll(assets, 0o755); err != nil {
		t.Fatal(err)
	}
	want := []byte("asset-bytes")
	if err := os.WriteFile(filepath.Join(assets, "tone.bin"), want, 0o644); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(root, "basic")
	if err := os.MkdirAll(work, 0o755); err != nil {
		t.Fatal(err)
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	if err := os.Chdir(work); err != nil {
		t.Fatal(err)
	}

	got, err := LoadAsset("tone.bin")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	if _, err := LoadAsset("missing.bin"); err == nil {
		t.Fatal("missing asset: expected an error")
	}
}
