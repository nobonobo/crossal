package crossal

// AudioListener as described here:
// https://www.w3.org/TR/webaudio-1.1/#AudioListener
type AudioListener interface {

	// PositionX returns an AudioParam representing the x
	// coordinate of the position of the listener.
	PositionX() AudioParam

	// PositionY returns an AudioParam representing the y
	// coordinate of the position of the listener.
	PositionY() AudioParam

	// PositionZ returns an AudioParam representing the z
	// coordinate of the position of the listener.
	PositionZ() AudioParam

	// ForwardX returns an AudioParam representing the x
	// coordinate of the forward orientation of the listener.
	ForwardX() AudioParam

	// ForwardY returns an AudioParam representing the y
	// coordinate of the forward orientation of the listener.
	ForwardY() AudioParam

	// ForwardZ returns an AudioParam representing the z
	// coordinate of the forward orientation of the listener.
	ForwardZ() AudioParam

	// UpX returns an AudioParam representing the x coordinate
	// of the up orientation of the listener.
	UpX() AudioParam

	// UpY returns an AudioParam representing the y coordinate
	// of the up orientation of the listener.
	UpY() AudioParam

	// UpZ returns an AudioParam representing the z coordinate
	// of the up orientation of the listener.
	UpZ() AudioParam

	// SetPosition sets the position of the listener in 3D space.
	SetPosition(x, y, z float32)

	// SetOrientation sets the forward and up directions of the
	// listener in 3D space.
	SetOrientation(x, y, z, xUp, yUp, zUp float32)
}
