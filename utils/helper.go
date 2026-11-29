package utils

import "github.com/nobonobo/crossal"

// Playback glue for examples and small programs: OnPlay,
// Monitor and KeepAlive have per-platform implementations
// in helper_native.go and helper_wasm.go.
//
//   - OnPlay: native runs the function immediately, web
//     runs it from the page's Play button (browsers require
//     a user gesture before audio can start).
//   - Monitor: native prints progress and waits for the end
//     or Ctrl+C, web just logs the end to the console.
//   - KeepAlive: native returns at once, web parks forever
//     so the exported Play handler stays registered.

// Wait blocks until a crossal Promise settles and returns its
// value or error.
func Wait[T any](promise crossal.Promise[T]) (T, error) {
	type result struct {
		value T
		err   error
	}
	ch := make(chan result, 1)
	promise.Then(func(value T) { ch <- result{value: value} })
	promise.Catch(func(err error) { ch <- result{err: err} })
	res := <-ch
	return res.value, res.err
}
