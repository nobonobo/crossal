package crossal

// ConvolverNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#ConvolverNode
type ConvolverNode interface {
	AudioNode

	// Buffer returns the AudioBuffer containing the impulse
	// response used by this ConvolverNode.
	Buffer() AudioBuffer

	// SetBuffer sets the AudioBuffer containing the impulse
	// response used by this ConvolverNode.
	SetBuffer(buffer AudioBuffer)

	// Normalize returns whether the impulse response is scaled
	// by an equal-power normalization.
	Normalize() bool

	// SetNormalize sets whether the impulse response is scaled
	// by an equal-power normalization.
	SetNormalize(normalize bool)
}
