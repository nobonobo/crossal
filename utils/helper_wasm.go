//go:build js && wasm

package utils

import (
	"fmt"
	"syscall/js"

	"github.com/nobonobo/crossal"
)

// OnPlay registers fn as the page's startBasic function,
// called by the Play button in the example's index.html.
// Only the first click runs fn.
func OnPlay(fn func()) {
	started := false
	js.Global().Set("startBasic", js.FuncOf(func(this js.Value, args []js.Value) interface{} {
		if started {
			return nil
		}
		started = true
		go fn()
		return nil
	}))
}

// Monitor logs the end of playback to the console.
func Monitor(ctx crossal.AudioContext, source crossal.AudioBufferSourceNode, duration float64) {
	source.SetOnEnded(func() { fmt.Println("finished") })
}

// KeepAlive parks forever so the Play handler registered by
// OnPlay stays alive.
func KeepAlive() { select {} }
