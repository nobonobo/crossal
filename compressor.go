package crossal

// DynamicsCompressorNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#DynamicsCompressorNode
type DynamicsCompressorNode interface {
	AudioNode

	// Threshold returns the decibel value above which the
	// compression will start taking effect.
	Threshold() AudioParam

	// Knee returns the decibel value representing the range
	// above the threshold where the curve smoothly transitions
	// to the compressed portion.
	Knee() AudioParam

	// Ratio returns the amount of change, in dB, needed in the
	// input for a 1 dB change in the output.
	Ratio() AudioParam

	// Reduction returns the amount of gain reduction currently
	// applied by the compressor to the signal, in dB.
	Reduction() float32

	// Attack returns the amount of time, in seconds, required
	// to reduce the gain by 10 dB.
	Attack() AudioParam

	// Release returns the amount of time, in seconds, required
	// to increase the gain by 10 dB.
	Release() AudioParam
}
