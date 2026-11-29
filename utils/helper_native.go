//go:build !(js && wasm)

package utils

import (
	"fmt"
	"os"
	"os/signal"
	"time"

	"github.com/nobonobo/crossal"
)

// OnPlay runs fn immediately: native playback needs no user
// gesture.
func OnPlay(fn func()) { fn() }

// Monitor prints playback progress once a second and blocks
// until the source ends or the user interrupts.
func Monitor(ctx crossal.AudioContext, source crossal.AudioBufferSourceNode, duration float64) {
	ended := make(chan struct{})
	source.SetOnEnded(func() { close(ended) })

	interrupt := make(chan os.Signal, 1)
	signal.Notify(interrupt, os.Interrupt)

	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ended:
			fmt.Println("finished")
			return
		case <-interrupt:
			fmt.Println("interrupted")
			return
		case <-ticker.C:
			fmt.Printf("\r%.0f / %.0fs", ctx.CurrentTime(), duration)
		}
	}
}

// KeepAlive returns immediately: on native, main ends when
// the playback in OnPlay returns.
func KeepAlive() {}
