//go:build !(js && wasm)

package utils

import (
	"fmt"
	"os"
	"path/filepath"
)

// LoadAsset reads the named asset from the local file
// system. The name is tried as given, then inside an
// "assets" directory, then inside "../assets", so the
// examples in this repository can share one asset folder.
func LoadAsset(name string) ([]byte, error) {
	candidates := []string{
		name,
		filepath.Join("assets", name),
		filepath.Join("..", "assets", name),
	}
	var err error
	for _, path := range candidates {
		var data []byte
		if data, err = os.ReadFile(path); err == nil {
			return data, nil
		}
	}
	return nil, fmt.Errorf("utils: load asset %q: %w", name, err)
}
