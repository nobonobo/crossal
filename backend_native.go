//go:build !(js && wasm)

package crossal

import (
	"fmt"
	"sync"

	"github.com/nobonobo/miniaudio"
)

// NewAudioContext creates a new AudioContext. On native
// platforms this is backed by a miniaudio Engine (see
// docs/design.md): the engine is created on the first Resume.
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

	// headless runs the engine without an output device
	// (miniaudio's NoDevice mode). It exists for tests, which
	// pump the engine with ReadPCMFrames instead.
	headless bool

	engine       *miniaudio.Engine
	engineConfig *miniaudio.EngineConfig
	destination  *nativeDestination
	listener     *nativeListener

	// mu guards the engine-side state: source materialization,
	// graph rewiring and the process callback's automation
	// application.
	mu      sync.Mutex
	sources []*sourceEngineState

	// Process-callback bookkeeping for pitch slewing: the
	// engine time of the previous application.
	lastProcessTime float64
	processStarted  bool
	fxNodes         []fxCarrier

	// oscTables caches the baked oscillator wavetables, one
	// per waveform type.
	oscTables map[OscillatorType][]float32
}

var _ AudioContext = (*nativeContext)(nil)

func (c *nativeContext) Destination() AudioDestinationNode { return c.destination }
func (c *nativeContext) SampleRate() float32               { return c.sampleRate }

func (c *nativeContext) CurrentTime() float64 {
	if c.engine == nil {
		return 0
	}
	return float64(c.engine.TimeInPCMFrames()) / float64(c.sampleRate)
}

func (c *nativeContext) Listener() AudioListener { return c.listener }
func (c *nativeContext) State() AudioContextState {
	return c.state
}

func (c *nativeContext) BaseLatency() float64 {
	// Estimate only: the engine does not expose a precise
	// figure through the wrapper.
	return 128.0 / float64(c.sampleRate)
}

func (c *nativeContext) OutputLatency() float64 { return 0 }

func (c *nativeContext) Resume() Promise[struct{}] {
	if c.state == AudioContextStateClosed {
		return rejected[struct{}](fmt.Errorf("crossal: context is closed"))
	}
	if c.engine == nil {
		config := miniaudio.NewEngineConfig()
		config.SetChannels(2)
		config.SetSampleRate(uint32(c.sampleRate))
		// Keep the mixing block at the Web Audio render
		// quantum so automation is applied at least every
		// 128 frames where the backend allows it.
		config.SetPeriodSizeInFrames(128)
		// Sounds inherit this default: their volume changes
		// are ramped per-sample inside the engine (about
		// 10 ms at 48 kHz) instead of stepping once per
		// block, which keeps gain automation such as a
		// setTarget tremolo as smooth as the browser's
		// per-sample evaluation.
		config.SetDefaultVolumeSmoothTimeInPCMFrames(512)
		if c.headless {
			config.SetNoDevice(true)
		}
		config.SetProcessUserData(c)
		config.SetOnProcess(func(userData any, framesOut []float32, frameCount uint64) {
			if ctx, ok := userData.(*nativeContext); ok {
				ctx.onEngineProcess()
			}
		})
		engine, err := miniaudio.NewEngine(config)
		if err != nil {
			config.Close()
			return rejected[struct{}](err)
		}
		// The config must outlive the engine: the engine reads
		// its callback registration through it.
		c.engineConfig = config
		c.engine = engine
		c.mu.Lock()
		c.materializePendingLocked()
		c.mu.Unlock()
	} else if !c.headless {
		// A device-backed engine was stopped by Suspend.
		if err := c.engine.Start(); err != nil {
			return rejected[struct{}](err)
		}
	}
	c.state = AudioContextStateRunning
	return resolved(struct{}{})
}

func (c *nativeContext) Suspend() Promise[struct{}] {
	if c.state == AudioContextStateRunning {
		if c.engine != nil && !c.headless {
			_ = c.engine.Stop()
		}
		c.state = AudioContextStateSuspended
	}
	return resolved(struct{}{})
}

func (c *nativeContext) Close() Promise[struct{}] {
	c.mu.Lock()
	for _, st := range c.sources {
		st.closeSound()
	}
	c.sources = nil
	for _, fx := range c.fxNodes {
		fx.closeNode()
	}
	c.fxNodes = nil
	c.mu.Unlock()
	if c.engine != nil {
		c.engine.Close()
		c.engine = nil
	}
	if c.engineConfig != nil {
		c.engineConfig.Close()
		c.engineConfig = nil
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
