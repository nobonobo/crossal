// Command compress is the drums pattern played through a
// master DynamicsCompressor. The voices are driven +9.5 dB
// into the compressor, and the ratio alternates every two
// bars between 20 (heavy limiting) and 1 (no compression),
// so the effect can be A/B compared within one run.
//
// The same code runs natively (on miniaudio, with crossal's
// own compressor DSP) and on the web (on wasmal / Web Audio).
package main

import (
	"fmt"

	"github.com/nobonobo/crossal"
	"github.com/nobonobo/crossal/utils"
)

const (
	bpm   = 112.0
	bars  = 8
	steps = 16 // steps per bar
)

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
	t0 := ctx.CurrentTime() + 0.1
	stepDur := 60 / bpm / 4
	barDur := stepDur * steps
	total := barDur * bars

	master := ctx.CreateGain()
	master.Gain().SetValue(0.9)
	master.ConnectToNode(ctx.Destination())

	comp := ctx.CreateDynamicsCompressor()
	comp.Threshold().SetValue(-20)
	comp.Knee().SetValue(6)
	comp.Attack().SetValue(0.002)
	comp.Release().SetValue(0.18)
	// Alternate two bars of hard limiting (ratio 20) with
	// two bars of no compression (ratio 1).
	for block := 0; block < bars/2; block++ {
		ratio := float32(1)
		if block%2 == 0 {
			ratio = 20
		}
		comp.Ratio().SetValueAtTime(ratio, t0+float64(block*2)*barDur)
	}
	comp.ConnectToNode(master)

	drive := ctx.CreateGain()
	drive.Gain().SetValue(3.0)
	drive.ConnectToNode(comp)

	noise := makeNoise(ctx)

	for bar := 0; bar < bars; bar++ {
		for step := 0; step < steps; step++ {
			t := t0 + float64(bar*steps+step)*stepDur
			if step%4 == 0 {
				kick(ctx, drive, t)
			}
			if step == 4 || step == 12 {
				snare(ctx, drive, noise, t)
			}
			switch {
			case step == 14 && bar%2 == 1:
				hat(ctx, drive, noise, t, true)
			case step%4 == 2:
				hat(ctx, drive, noise, t, false)
			}
		}
	}

	fmt.Printf("compress: %.0f BPM, %d bars, %.1fs (bars 1-2 limited, 3-4 bypassed, 5-6 limited, 7-8 bypassed)\n", bpm, bars, total)
	finish(ctx, t0, total)
}

// makeNoise returns a one-second white-noise buffer,
// generated with a fixed-seed LCG so the samples are the
// same on every platform.
func makeNoise(ctx crossal.AudioContext) crossal.AudioBuffer {
	sr := ctx.SampleRate()
	data := make([]float32, uint32(sr))
	state := uint32(22222)
	for i := range data {
		state = state*1664525 + 1013904223
		data[i] = float32(int32(state)) / 2147483648
	}
	buffer := ctx.CreateBuffer(1, uint32(sr), sr)
	buffer.GetChannelData(0).CopyFrom(data)
	return buffer
}

func kick(ctx crossal.AudioContext, out crossal.AudioNode, t float64) {
	osc := ctx.CreateOscillator()
	osc.SetType(crossal.OscillatorTypeSine)
	osc.Frequency().SetValueAtTime(150, t)
	osc.Frequency().ExponentialRampToValueAtTime(43, t+0.11)
	g := ctx.CreateGain()
	g.Gain().SetValueAtTime(0.9, t)
	g.Gain().ExponentialRampToValueAtTime(0.001, t+0.24)
	osc.ConnectToNode(g)
	g.ConnectToNode(out)
	osc.Start(t)
	osc.Stop(t + 0.26)
}

func snare(ctx crossal.AudioContext, out crossal.AudioNode, noise crossal.AudioBuffer, t float64) {
	src := ctx.CreateBufferSource()
	src.SetBuffer(noise)
	g := ctx.CreateGain()
	g.Gain().SetValueAtTime(0.5, t)
	g.Gain().ExponentialRampToValueAtTime(0.001, t+0.11)
	src.ConnectToNode(g)
	g.ConnectToNode(out)
	src.Start(t)
	src.Stop(t + 0.13)

	osc := ctx.CreateOscillator()
	osc.SetType(crossal.OscillatorTypeTriangle)
	osc.Frequency().SetValue(190)
	og := ctx.CreateGain()
	og.Gain().SetValueAtTime(0.3, t)
	og.Gain().ExponentialRampToValueAtTime(0.001, t+0.08)
	osc.ConnectToNode(og)
	og.ConnectToNode(out)
	osc.Start(t)
	osc.Stop(t + 0.1)
}

func hat(ctx crossal.AudioContext, out crossal.AudioNode, noise crossal.AudioBuffer, t float64, open bool) {
	dur := 0.03
	if open {
		dur = 0.28
	}
	src := ctx.CreateBufferSource()
	src.SetBuffer(noise)
	g := ctx.CreateGain()
	g.Gain().SetValueAtTime(0.32, t)
	g.Gain().ExponentialRampToValueAtTime(0.001, t+dur)
	src.ConnectToNode(g)
	g.ConnectToNode(out)
	src.Start(t)
	src.Stop(t + dur + 0.02)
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
