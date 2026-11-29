package crossal

// GainNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#GainNode
type GainNode interface {
	AudioNode

	// Gain returns an AudioParam representing the amount of
	// gain to apply.
	Gain() AudioParam
}
