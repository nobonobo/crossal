//go:build !(js && wasm)

package crossal

import (
	"fmt"
	"unsafe"

	"github.com/nobonobo/miniaudio"
)

// NewAudioContext creates a new AudioContext. On native
// platforms this is backed by miniaudio, with the node graph
// rendered in Go (see docs/design.md).
func NewAudioContext(options AudioContextOptions) AudioContext {
	sampleRate := options.SampleRate
	if sampleRate == 0 {
		sampleRate = 48000
	}
	ctx := &nativeContext{
		sampleRate: sampleRate,
		state:      AudioContextStateSuspended,
	}
	ctx.destination = &nativeDestination{
		nativeNode: nativeNode{ctx: ctx, numInputs: 1, numOutputs: 0},
	}
	ctx.destination.owner = ctx.destination
	ctx.listener = newNativeListener(ctx)
	return ctx
}

// resolvedPromise is a Promise that has already resolved with
// a value (or an error). Then/Catch invoke the callback
// immediately.
type resolvedPromise[T any] struct {
	value T
	err   error
}

func (p *resolvedPromise[T]) Then(cb func(T)) CleanupFunc {
	if p.err == nil && cb != nil {
		cb(p.value)
	}
	return func() {}
}

func (p *resolvedPromise[T]) Catch(cb func(error)) CleanupFunc {
	if p.err != nil && cb != nil {
		cb(p.err)
	}
	return func() {}
}

func resolved[T any](value T) Promise[T] {
	return &resolvedPromise[T]{value: value}
}

func rejected[T any](err error) Promise[T] {
	return &resolvedPromise[T]{err: err}
}

type nativeContext struct {
	sampleRate float32
	state      AudioContextState

	device       *miniaudio.Device
	deviceConfig *miniaudio.DeviceConfig
	destination  *nativeDestination
	listener     *nativeListener

	// framesRendered counts the frames the renderer has
	// produced and drives CurrentTime.
	framesRendered uint64

	// quantumCounter is a monotonic render quantum counter
	// used for per-quantum memoization.
	quantumCounter uint64
}

var _ AudioContext = (*nativeContext)(nil)

func (c *nativeContext) Destination() AudioDestinationNode { return c.destination }
func (c *nativeContext) SampleRate() float32               { return c.sampleRate }

func (c *nativeContext) CurrentTime() float64 {
	return float64(c.framesRendered) / float64(c.sampleRate)
}

func (c *nativeContext) Listener() AudioListener { return c.listener }
func (c *nativeContext) State() AudioContextState {
	return c.state
}

func (c *nativeContext) BaseLatency() float64 {
	// One render quantum of latency; refined in Phase 1.
	return 128.0 / float64(c.sampleRate)
}

func (c *nativeContext) OutputLatency() float64 { return 0 }

func (c *nativeContext) Resume() Promise[struct{}] {
	if c.state == AudioContextStateClosed {
		return rejected[struct{}](fmt.Errorf("crossal: context is closed"))
	}
	if c.device == nil {
		config := miniaudio.NewDeviceConfig(miniaudio.DeviceTypePlayback)
		config.SetPlaybackFormat(miniaudio.FormatF32)
		config.SetPlaybackChannels(2)
		config.SetSampleRate(uint32(c.sampleRate))
		config.SetDataCallback(func(device *miniaudio.Device, userData any, output, input []byte, frameCount uint32) {
			if frameCount == 0 || len(output) == 0 || c.state != AudioContextStateRunning {
				return
			}
			frames := unsafe.Slice((*float32)(unsafe.Pointer(&output[0])), int(frameCount)*2)
			c.renderFrames(frames, int(frameCount))
		})
		device, err := miniaudio.NewDevice(nil, config)
		if err != nil {
			config.Close()
			return rejected[struct{}](err)
		}
		// The config must outlive the device: the device reads
		// its callback registration through it.
		c.deviceConfig = config
		c.device = device
	}
	if err := c.device.Start(); err != nil {
		return rejected[struct{}](err)
	}
	c.state = AudioContextStateRunning
	return resolved(struct{}{})
}

func (c *nativeContext) Suspend() Promise[struct{}] {
	if c.state == AudioContextStateRunning {
		if c.device != nil {
			_ = c.device.Stop()
		}
		c.state = AudioContextStateSuspended
	}
	return resolved(struct{}{})
}

func (c *nativeContext) Close() Promise[struct{}] {
	if c.device != nil {
		c.device.Close()
		c.device = nil
	}
	if c.deviceConfig != nil {
		c.deviceConfig.Close()
		c.deviceConfig = nil
	}
	c.state = AudioContextStateClosed
	return resolved(struct{}{})
}

func (c *nativeContext) CreateBuffer(numChannels, length uint32, sampleRate float32) AudioBuffer {
	return newNativeBuffer(numChannels, length, sampleRate)
}

func (c *nativeContext) DecodeAudioData(data []byte) Promise[AudioBuffer] {
	config := miniaudio.NewDecoderConfig(miniaudio.FormatF32, 2, uint32(c.sampleRate))
	defer config.Close()
	decoder, err := miniaudio.NewDecoderFromMemory(data, config)
	if err != nil {
		return rejected[AudioBuffer](err)
	}
	defer decoder.Close()

	length, err := decoder.LengthInPCMFrames()
	if err != nil {
		return rejected[AudioBuffer](err)
	}
	interleaved := make([]float32, length*2)
	read, err := decoder.ReadPCMFrames(interleaved)
	if err != nil {
		return rejected[AudioBuffer](err)
	}
	interleaved = interleaved[:read*2]

	buffer := newNativeBuffer(2, uint32(read), c.sampleRate)
	for ch := uint32(0); ch < 2; ch++ {
		channel := buffer.channels[ch]
		for i := uint64(0); i < read; i++ {
			channel[i] = interleaved[i*2+uint64(ch)]
		}
	}
	return resolved[AudioBuffer](buffer)
}

func (c *nativeContext) CreateGain() GainNode {
	node := &nativeGain{
		nativeNode: nativeNode{ctx: c, numInputs: 1, numOutputs: 1},
		gain:       newNativeParam(1, -3.4028235e38, 3.4028235e38),
	}
	node.owner = node
	return node
}

func (c *nativeContext) CreateOscillator() OscillatorNode {
	nyquist := c.sampleRate / 2
	node := &nativeOscillator{
		nativeNode: nativeNode{ctx: c, numInputs: 0, numOutputs: 1},
		typ:        OscillatorTypeSine,
		frequency:  newNativeParam(440, -nyquist, nyquist),
		detune:     newNativeParam(0, -153600, 153600),
	}
	node.owner = node
	return node
}

func (c *nativeContext) CreateBufferSource() AudioBufferSourceNode {
	node := &nativeBufferSource{
		nativeNode:   nativeNode{ctx: c, numInputs: 0, numOutputs: 1},
		playbackRate: newNativeParam(1, -3.4028235e38, 3.4028235e38),
		detune:       newNativeParam(0, -153600, 153600),
	}
	node.owner = node
	return node
}

func (c *nativeContext) CreateBiquadFilter() BiquadFilterNode {
	nyquist := c.sampleRate / 2
	node := &nativeBiquadFilter{
		nativeNode: nativeNode{ctx: c, numInputs: 1, numOutputs: 1},
		typ:        BiquadFilterTypeLowpass,
		frequency:  newNativeParam(350, 0, nyquist),
		detune:     newNativeParam(0, -153600, 153600),
		q:          newNativeParam(1, -3.4028235e38, 3.4028235e38),
		gain:       newNativeParam(0, -3.4028235e38, 3.4028235e38),
	}
	node.owner = node
	return node
}

func (c *nativeContext) CreateDelay(maxDelayTime float64) DelayNode {
	node := &nativeDelay{
		nativeNode: nativeNode{ctx: c, numInputs: 1, numOutputs: 1},
		delayTime:  newNativeParam(0, 0, float32(maxDelayTime)),
		maxDelay:   maxDelayTime,
	}
	node.owner = node
	return node
}

func (c *nativeContext) CreateConvolver() ConvolverNode {
	node := &nativeConvolver{
		nativeNode: nativeNode{ctx: c, numInputs: 1, numOutputs: 1},
		normalize:  true,
	}
	node.owner = node
	return node
}

func (c *nativeContext) CreateDynamicsCompressor() DynamicsCompressorNode {
	node := &nativeCompressor{
		nativeNode: nativeNode{ctx: c, numInputs: 1, numOutputs: 1},
		threshold:  newNativeParam(-24, -100, 0),
		knee:       newNativeParam(30, 0, 40),
		ratio:      newNativeParam(12, 1, 20),
		attack:     newNativeParam(0.003, 0, 1),
		release:    newNativeParam(0.25, 0, 1),
	}
	node.owner = node
	return node
}

func (c *nativeContext) CreateIIRFilter(feedforward, feedback []float64) IIRFilterNode {
	node := &nativeIIRFilter{
		nativeNode:  nativeNode{ctx: c, numInputs: 1, numOutputs: 1},
		feedforward: append([]float64(nil), feedforward...),
		feedback:    append([]float64(nil), feedback...),
	}
	node.owner = node
	return node
}

func (c *nativeContext) CreatePanner() PannerNode {
	node := &nativePanner{
		nativeNode:    nativeNode{ctx: c, numInputs: 1, numOutputs: 1},
		panningModel:  PanningModelTypeEqualPower,
		distanceModel: DistanceModelTypeInverse,
		refDistance:   1,
		maxDistance:   10000,
		rolloffFactor: 1,
		coneInner:     360,
		coneOuter:     360,
		coneOuterGain: 0,
		positionX:     newNativeParam(0, -3.4028235e38, 3.4028235e38),
		positionY:     newNativeParam(0, -3.4028235e38, 3.4028235e38),
		positionZ:     newNativeParam(0, -3.4028235e38, 3.4028235e38),
		orientationX:  newNativeParam(1, -3.4028235e38, 3.4028235e38),
		orientationY:  newNativeParam(0, -3.4028235e38, 3.4028235e38),
		orientationZ:  newNativeParam(0, -3.4028235e38, 3.4028235e38),
	}
	node.owner = node
	return node
}

func (c *nativeContext) CreateStereoPanner() StereoPannerNode {
	node := &nativeStereoPanner{
		nativeNode: nativeNode{ctx: c, numInputs: 1, numOutputs: 1},
		pan:        newNativeParam(0, -1, 1),
	}
	node.owner = node
	return node
}
