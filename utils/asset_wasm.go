//go:build js && wasm

package utils

// LoadAsset fetches the named asset relative to the page
// that hosts the program.
func LoadAsset(name string) ([]byte, error) {
	return FetchBytes(name)
}
