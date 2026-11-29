package crossal

// AudioContextState as described here:
// https://www.w3.org/TR/webaudio-1.1/#enumdef-audiocontextstate
type AudioContextState string

const (
	AudioContextStateSuspended AudioContextState = "suspended"
	AudioContextStateRunning   AudioContextState = "running"
	AudioContextStateClosed    AudioContextState = "closed"
)

// BaseAudioContext as described here:
// https://www.w3.org/TR/webaudio-1.1/#BaseAudioContext
type BaseAudioContext interface {

	// Destination returns an AudioDestinationNode representing
	// the final destination of all audio in the context.
	Destination() AudioDestinationNode

	// SampleRate returns the sample rate (in samples per second)
	// at which the AudioContext handles audio.
	SampleRate() float32

	// CurrentTime returns the current time of the audio context
	// in seconds.
	CurrentTime() float64

	// Listener returns an AudioListener object which can be used
	// to control the position and orientation of the listener in
	// 3D space.
	Listener() AudioListener

	// State returns the current state of the audio context.
	State() AudioContextState

	// CreateBiquadFilter creates a BiquadFilterNode.
	CreateBiquadFilter() BiquadFilterNode

	// CreateBuffer creates an empty AudioBuffer with the specified
	// number of channels, length in sample-frames, and sample rate.
	CreateBuffer(numChannels, length uint32, sampleRate float32) AudioBuffer

	// CreateBufferSource creates an AudioBufferSourceNode.
	CreateBufferSource() AudioBufferSourceNode

	// CreateConvolver creates a ConvolverNode.
	CreateConvolver() ConvolverNode

	// CreateDelay creates a DelayNode.
	CreateDelay(maxDelayTime float64) DelayNode

	// CreateDynamicsCompressor creates a DynamicsCompressorNode.
	CreateDynamicsCompressor() DynamicsCompressorNode

	// CreateGain creates a GainNode.
	CreateGain() GainNode

	// CreateIIRFilter creates an IIRFilterNode.
	CreateIIRFilter(feedforward, feedback []float64) IIRFilterNode

	// CreateOscillator creates an OscillatorNode.
	CreateOscillator() OscillatorNode

	// CreatePanner creates a PannerNode.
	CreatePanner() PannerNode

	// CreateStereoPanner creates a StereoPannerNode.
	CreateStereoPanner() StereoPannerNode

	// DecodeAudioData decodes the audio data contained in the
	// given byte slice.
	DecodeAudioData(data []byte) Promise[AudioBuffer]
}

// AudioContext as described here:
// https://www.w3.org/TR/webaudio-1.1/#AudioContext
type AudioContext interface {
	BaseAudioContext

	// BaseLatency returns the base latency of the audio context
	// in seconds.
	BaseLatency() float64

	// OutputLatency returns the output latency of the audio
	// hardware in seconds.
	OutputLatency() float64

	// Close closes the audio context, releasing any system audio
	// resources that it uses.
	Close() Promise[struct{}]

	// Resume resumes the progression of time in the audio
	// context.
	Resume() Promise[struct{}]

	// Suspend suspends the progression of time in the audio
	// context, pausing audio playback and processing until
	// Resume() is called.
	Suspend() Promise[struct{}]
}

// AudioContextOptions as described here:
// https://www.w3.org/TR/webaudio-1.1/#dictdef-audiocontextoptions
//
// The zero value of each field leaves that option unspecified.
type AudioContextOptions struct {

	// LatencyHint identifies the type of playback, which affects
	// tradeoffs between audio output latency and power
	// consumption. If unspecified, the interactive category is
	// used.
	LatencyHint AudioContextLatencyHint

	// SampleRate sets the sample rate of the AudioContext, in
	// samples per second. If zero, the sample rate of the
	// current output device is used.
	SampleRate float32
}

// AudioContextLatencyCategory as described here:
// https://www.w3.org/TR/webaudio-1.1/#enumdef-audiocontextlatencycategory
type AudioContextLatencyCategory string

const (
	AudioContextLatencyCategoryBalanced    AudioContextLatencyCategory = "balanced"
	AudioContextLatencyCategoryInteractive AudioContextLatencyCategory = "interactive"
	AudioContextLatencyCategoryPlayback    AudioContextLatencyCategory = "playback"
)

// AudioContextLatencyHint represents the latencyHint member of
// AudioContextOptions, which is either an
// AudioContextLatencyCategory or a preferred latency in seconds.
//
// The zero value leaves the latency hint unspecified. Use
// LatencyHintCategory or LatencyHintSeconds to create one.
type AudioContextLatencyHint struct {
	category AudioContextLatencyCategory
	seconds  float64
	isSet    bool
}

// LatencyHintCategory returns an AudioContextLatencyHint that
// requests the specified latency category.
func LatencyHintCategory(category AudioContextLatencyCategory) AudioContextLatencyHint {
	return AudioContextLatencyHint{
		category: category,
		isSet:    true,
	}
}

// LatencyHintSeconds returns an AudioContextLatencyHint that
// requests the specified latency in seconds.
func LatencyHintSeconds(seconds float64) AudioContextLatencyHint {
	return AudioContextLatencyHint{
		seconds: seconds,
		isSet:   true,
	}
}
