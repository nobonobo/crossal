package crossal

// AudioScheduledSourceNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#AudioScheduledSourceNode
type AudioScheduledSourceNode interface {
	AudioNode

	// Start starts playback of the audio source at the specified
	// time. If it is zero or before [AudioContext.CurrentTime],
	// the audio will start immediately.
	Start(when float64)

	// Stop stops playback of the audio source at the specified
	// time. If it is zero or before [AudioContext.CurrentTime],
	// the audio will stop immediately.
	Stop(when float64)

	// SetOnEnded sets a callback that will be called when the
	// audio source has finished playing. The returned
	// CleanupFunc should be called when the callback is no
	// longer needed; each invocation replaces the previous
	// callback.
	SetOnEnded(onEnded func()) CleanupFunc
}

// AudioBufferSourceNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#AudioBufferSourceNode
type AudioBufferSourceNode interface {
	AudioScheduledSourceNode

	// Buffer returns the AudioBuffer that is being used as the
	// source of the audio data.
	Buffer() AudioBuffer

	// SetBuffer sets the AudioBuffer that is being used as the
	// source of the audio data.
	SetBuffer(buffer AudioBuffer)

	// PlaybackRate returns an AudioParam that controls the rate
	// at which the audio is played back.
	PlaybackRate() AudioParam

	// Detune returns an AudioParam that controls the detuning
	// of the audio source in cents.
	Detune() AudioParam

	// Loop returns whether the audio source should loop within
	// [AudioBufferSourceNode.LoopStart] and
	// [AudioBufferSourceNode.LoopEnd].
	Loop() bool

	// SetLoop sets whether the audio source should loop.
	SetLoop(loop bool)

	// LoopStart returns the time in seconds within the audio
	// buffer at which the loop should start.
	LoopStart() float64

	// SetLoopStart sets the time in seconds within the audio
	// buffer at which the loop should start.
	SetLoopStart(start float64)

	// LoopEnd returns the time in seconds within the audio
	// buffer at which the loop should end.
	LoopEnd() float64

	// SetLoopEnd sets the time in seconds within the audio
	// buffer at which the loop should end.
	SetLoopEnd(end float64)

	// StartOffset starts playback at the specified time and
	// with the specified offset.
	StartOffset(when, offset float64)

	// StartOffsetDuration starts playback at the specified
	// time, with the specified offset and duration.
	StartOffsetDuration(when, offset, duration float64)
}
