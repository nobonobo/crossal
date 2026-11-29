// Command crossfade plays the shared BGM asset in three
// segments taken from different offsets of the song, with
// four-second gain crossfades between them and a fade-out
// at the end: seamless-loop technique built from
// BufferSources and ramp automation.
//
// The same code runs natively (on miniaudio) and on the web
// (on wasmal / Web Audio).
package main

import (
	"fmt"

	"github.com/nobonobo/crossal"
	"github.com/nobonobo/crossal/utils"
)

const (
	segment = 20.0 // seconds each segment is given
	fade    = 4.0  // crossfade length
	total   = 48.0
)

// segments are the song offsets (in seconds) the three
// passes start from.
var segments = []float64{0, 40, 80}

func main() {
	utils.OnPlay(play)
	utils.KeepAlive()
}

func play() {
	ctx := crossal.NewAudioContext(crossal.AudioContextOptions{})
	if _, err := utils.Wait(ctx.Resume()); err != nil {
		fmt.Println("resume:", err)
		return
	}

	data, err := utils.LoadAsset("../assets/rally-bgm.mp3")
	if err != nil {
		fmt.Println("load:", err)
		return
	}
	buffer, err := utils.Wait(ctx.DecodeAudioData(data))
	if err != nil {
		fmt.Println("decode:", err)
		return
	}

	master := ctx.CreateGain()
	master.Gain().SetValue(0.9)
	master.ConnectToNode(ctx.Destination())

	t0 := ctx.CurrentTime() + 0.1
	for i, offset := range segments {
		start := t0 + float64(i)*(segment-fade)
		end := start + segment
		if i == len(segments)-1 {
			end = t0 + total
		}

		source := ctx.CreateBufferSource()
		source.SetBuffer(buffer)
		g := ctx.CreateGain()
		source.ConnectToNode(g)
		g.ConnectToNode(master)

		gp := g.Gain()
		if i == 0 {
			gp.SetValueAtTime(0.9, start)
		} else {
			gp.SetValueAtTime(0, start)
			gp.LinearRampToValueAtTime(0.9, start+fade)
		}
		gp.SetValueAtTime(0.9, end-fade)
		gp.LinearRampToValueAtTime(0, end)

		source.StartOffset(start, offset)
		source.Stop(end + 0.1)
		fmt.Printf("segment %d: song offset %.0fs, plays %.0f-%.0fs\n",
			i+1, offset, start-t0, end-t0)
	}

	fmt.Printf("crossfade: %.0fs total\n", total)
	finish(ctx, t0, total)
}

// finish waits until the performance is over: a silent tail
// source, connected through a muted gain so the renderer
// pulls it, ends at t0+duration and utils.Monitor waits for
// its onended.
func finish(ctx crossal.AudioContext, t0, duration float64) {
	silent := ctx.CreateBuffer(1, 1, ctx.SampleRate())
	tail := ctx.CreateBufferSource()
	tail.SetBuffer(silent)
	mute := ctx.CreateGain()
	mute.Gain().SetValue(0)
	tail.ConnectToNode(mute)
	mute.ConnectToNode(ctx.Destination())
	tail.Start(t0 + duration)
	utils.Monitor(ctx, tail, duration)
}
