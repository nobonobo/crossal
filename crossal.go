// Package crossal provides a single Web Audio style API for
// audio engines on macOS, Linux, Windows and WASM.
//
// The API mirrors github.com/mokiat/wasmal (and thereby the
// W3C Web Audio API 1.1), so the same user code runs everywhere:
// on WASM the calls are delegated to the browser through wasmal,
// on native platforms they are served by a Go renderer backed
// by miniaudio.
//
// See docs/design.md for the design.
package crossal

// CleanupFunc is a function that must be called to release
// resources associated with a callback registration.
type CleanupFunc func()

// Promise represents an asynchronous operation that resolves
// with a value of type T, mirroring wasmal's Promise.
type Promise[T any] interface {

	// Then registers a callback to be called when the Promise
	// is resolved. If the Promise is rejected, the callback is
	// not invoked. The returned CleanupFunc must be called to
	// release resources associated with the callback.
	Then(cb func(value T)) CleanupFunc

	// Catch registers a callback to be called when the Promise
	// is rejected with an error. The returned CleanupFunc must
	// be called to release resources associated with the
	// callback.
	Catch(cb func(err error)) CleanupFunc
}
