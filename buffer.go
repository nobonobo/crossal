package crossal

// Float32Array provides access to float32 sample data.
type Float32Array interface {
	Get(index int) float32
	Set(index int, value float32)

	// CopyFrom copies the given data into the array.
	// (Not per spec; mirrors wasmal.)
	CopyFrom(data []float32)
}

// AudioBuffer as described here:
// https://www.w3.org/TR/webaudio-1.1/#AudioBuffer
type AudioBuffer interface {

	// SampleRate returns the sample rate of the PCM audio data
	// in the buffer, in samples per second.
	SampleRate() float32

	// Length returns the length of the PCM audio data in the
	// buffer, in sample-frames.
	Length() uint32

	// Duration returns the duration of the PCM audio data in
	// the buffer, in seconds.
	Duration() float64

	// NumberOfChannels returns the number of discrete audio
	// channels described by the buffer.
	NumberOfChannels() uint32

	// GetChannelData returns a Float32Array containing the PCM
	// audio data associated with the specified channel.
	GetChannelData(channel uint32) Float32Array

	// CopyToChannel copies the samples from source into the
	// specified channel of the buffer, starting at the
	// sample-frame specified by bufferOffset.
	CopyToChannel(source []float32, channel, bufferOffset uint32)
}
