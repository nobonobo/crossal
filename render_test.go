//go:build !(js && wasm)

package crossal

import (
	"math"
	"testing"
)

func TestRenderGainChain(t *testing.T) {
	ctx := NewAudioContext(AudioContextOptions{}).(*nativeContext)

	buffer := ctx.CreateBuffer(2, 256, 48000)
	fill := make([]float32, 256)
	for i := range fill {
		fill[i] = 0.5
	}
	buffer.CopyToChannel(fill, 0, 0)
	buffer.CopyToChannel(fill, 1, 0)

	source := ctx.CreateBufferSource()
	source.SetBuffer(buffer)
	gain := ctx.CreateGain()
	gain.Gain().SetValue(0.5)
	source.ConnectToNode(gain)
	gain.ConnectToNode(ctx.Destination())
	source.Start(0)

	out := make([]float32, 128*2)
	ctx.renderFrames(out, 128)
	for i, v := range out {
		if math.Abs(float64(v-0.25)) > 1e-6 {
			t.Fatalf("sample %d: got %v, want 0.25", i, v)
		}
	}
	if got := ctx.CurrentTime(); math.Abs(got-128.0/48000.0) > 1e-9 {
		t.Fatalf("current time: got %v", got)
	}
}

func TestRenderOscillator(t *testing.T) {
	ctx := NewAudioContext(AudioContextOptions{}).(*nativeContext)

	osc := ctx.CreateOscillator()
	osc.ConnectToNode(ctx.Destination())
	osc.Start(0)

	frames := 4800 // 0.1 s at 48 kHz
	out := make([]float32, frames*2)
	ctx.renderFrames(out, frames)

	crossings := 0
	peak := 0.0
	for i := 0; i < frames; i++ {
		v := float64(out[i*2])
		if math.Abs(v) > peak {
			peak = math.Abs(v)
		}
		if i > 0 && (out[(i-1)*2] < 0) != (out[i*2] < 0) {
			crossings++
		}
	}
	// 440 Hz over 0.1 s: about 88 zero crossings.
	if crossings < 84 || crossings > 92 {
		t.Fatalf("zero crossings: got %d, want ~88", crossings)
	}
	if peak < 0.99 {
		t.Fatalf("peak: got %v, want ~1", peak)
	}
}

func TestRenderBufferSourceEnd(t *testing.T) {
	ctx := NewAudioContext(AudioContextOptions{}).(*nativeContext)

	buffer := ctx.CreateBuffer(1, 64, 48000)
	fill := make([]float32, 64)
	for i := range fill {
		fill[i] = 1
	}
	buffer.CopyToChannel(fill, 0, 0)

	ended := false
	source := ctx.CreateBufferSource()
	source.SetBuffer(buffer)
	source.SetOnEnded(func() { ended = true })
	source.ConnectToNode(ctx.Destination())
	source.Start(0)

	out := make([]float32, 128*2)
	ctx.renderFrames(out, 128)
	for i := 0; i < 64; i++ {
		if out[i*2] != 1 {
			t.Fatalf("frame %d: got %v, want 1", i, out[i*2])
		}
	}
	for i := 64; i < 128; i++ {
		if out[i*2] != 0 {
			t.Fatalf("frame %d: got %v, want 0 after end", i, out[i*2])
		}
	}
	if !ended {
		t.Fatal("onEnded was not called")
	}
}

func TestParamValueAt(t *testing.T) {
	p := newNativeParam(0, -1, 1)
	p.SetValueAtTime(0, 0)
	p.LinearRampToValueAtTime(1, 0.1)
	if got := p.valueAt(0.05); math.Abs(float64(got-0.5)) > 1e-6 {
		t.Fatalf("linear ramp midpoint: got %v, want 0.5", got)
	}
	if got := p.valueAt(0.2); got != 1 {
		t.Fatalf("linear ramp end: got %v, want 1", got)
	}

	p2 := newNativeParam(0, -1, 1)
	p2.SetTargetAtTime(1, 0, 0.1)
	want := 1 - math.Exp(-1)
	if got := p2.valueAt(0.1); math.Abs(float64(got)-want) > 1e-5 {
		t.Fatalf("set target: got %v, want %v", got, want)
	}
}
