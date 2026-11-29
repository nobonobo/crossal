//go:build !(js && wasm)

package crossal

import "testing"

// API-level tests for the native backend. They need no audible
// output; the graph renderer is Phase 1 work.

func TestContextLifecycle(t *testing.T) {
	ctx := NewAudioContext(AudioContextOptions{})
	if got := ctx.State(); got != AudioContextStateSuspended {
		t.Fatalf("initial state: got %v, want suspended", got)
	}
	if got := ctx.SampleRate(); got != 48000 {
		t.Fatalf("sample rate: got %v, want 48000", got)
	}

	resumed := false
	ctx.Resume().Then(func(struct{}) { resumed = true })
	if !resumed {
		t.Fatal("Resume promise did not resolve")
	}
	if got := ctx.State(); got != AudioContextStateRunning {
		t.Fatalf("state after Resume: got %v, want running", got)
	}

	ctx.Suspend()
	if got := ctx.State(); got != AudioContextStateSuspended {
		t.Fatalf("state after Suspend: got %v, want suspended", got)
	}

	ctx.Close()
	if got := ctx.State(); got != AudioContextStateClosed {
		t.Fatalf("state after Close: got %v, want closed", got)
	}
}

func TestNodesAndParams(t *testing.T) {
	ctx := NewAudioContext(AudioContextOptions{})

	gain := ctx.CreateGain()
	if got := gain.Gain().Value(); got != 1 {
		t.Fatalf("gain default: got %v, want 1", got)
	}
	gain.Gain().SetValue(0.5)
	if got := gain.Gain().Value(); got != 0.5 {
		t.Fatalf("gain after set: got %v, want 0.5", got)
	}
	gain.Gain().SetValueAtTime(0.25, 1.0)
	gain.Gain().LinearRampToValueAtTime(0.75, 2.0)
	gain.Gain().CancelScheduledValues(1.5)

	osc := ctx.CreateOscillator()
	if got := osc.Type(); got != OscillatorTypeSine {
		t.Fatalf("oscillator type: got %v, want sine", got)
	}
	if got := osc.Frequency().Value(); got != 440 {
		t.Fatalf("oscillator frequency: got %v, want 440", got)
	}

	osc.ConnectToNode(gain)
	gain.ConnectToNode(ctx.Destination())
	gain.ConnectToParam(osc.Detune())
	osc.DisconnectFromNode(gain)
	gain.Disconnect()

	if got := ctx.Destination().MaxChannelCount(); got != 2 {
		t.Fatalf("max channel count: got %v, want 2", got)
	}
	if got := ctx.Listener().ForwardZ().Value(); got != -1 {
		t.Fatalf("listener forward z: got %v, want -1", got)
	}
}

func TestBufferRoundTrip(t *testing.T) {
	ctx := NewAudioContext(AudioContextOptions{})

	buffer := ctx.CreateBuffer(2, 4, 48000)
	if got := buffer.Length(); got != 4 {
		t.Fatalf("length: got %v, want 4", got)
	}
	if got := buffer.Duration(); got != 4.0/48000.0 {
		t.Fatalf("duration: got %v", got)
	}
	buffer.CopyToChannel([]float32{0.1, 0.2, 0.3, 0.4}, 1, 0)
	data := buffer.GetChannelData(1)
	if got := data.Get(2); got != 0.3 {
		t.Fatalf("channel data: got %v, want 0.3", got)
	}
	data.Set(0, 0.9)
	if got := buffer.GetChannelData(1).Get(0); got != 0.9 {
		t.Fatalf("channel data after set: got %v, want 0.9", got)
	}

	source := ctx.CreateBufferSource()
	source.SetBuffer(buffer)
	if source.Buffer() != buffer {
		t.Fatal("buffer source did not retain the buffer")
	}
	source.SetLoop(true)
	source.StartOffset(0, 0.5)
}
