package crossal

// DistanceModelType as described here:
// https://www.w3.org/TR/webaudio-1.1/#enumdef-distancemodeltype
type DistanceModelType string

const (
	DistanceModelTypeLinear      DistanceModelType = "linear"
	DistanceModelTypeInverse     DistanceModelType = "inverse"
	DistanceModelTypeExponential DistanceModelType = "exponential"
)

// PanningModelType as described here:
// https://www.w3.org/TR/webaudio-1.1/#enumdef-panningmodeltype
type PanningModelType string

const (
	PanningModelTypeEqualPower PanningModelType = "equalpower"
	PanningModelTypeHRTF       PanningModelType = "HRTF"
)

// PannerNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#PannerNode
type PannerNode interface {
	AudioNode

	// PanningModel returns the current panning model used by
	// the PannerNode.
	PanningModel() PanningModelType

	// SetPanningModel sets the panning model used by the
	// PannerNode. The default value is "equalpower".
	SetPanningModel(model PanningModelType)

	// PositionX returns an AudioParam representing the x-axis
	// position of the audio source in 3D space.
	PositionX() AudioParam

	// PositionY returns an AudioParam representing the y-axis
	// position of the audio source in 3D space.
	PositionY() AudioParam

	// PositionZ returns an AudioParam representing the z-axis
	// position of the audio source in 3D space.
	PositionZ() AudioParam

	// OrientationX returns an AudioParam representing the
	// x-axis orientation of the audio source in 3D space.
	OrientationX() AudioParam

	// OrientationY returns an AudioParam representing the
	// y-axis orientation of the audio source in 3D space.
	OrientationY() AudioParam

	// OrientationZ returns an AudioParam representing the
	// z-axis orientation of the audio source in 3D space.
	OrientationZ() AudioParam

	// SetPosition sets the position of the audio source in 3D
	// space.
	SetPosition(x, y, z float32)

	// SetOrientation sets the direction in which the audio
	// source is pointing in 3D space.
	SetOrientation(x, y, z float32)

	// DistanceModel returns the current distance model used by
	// the PannerNode.
	DistanceModel() DistanceModelType

	// SetDistanceModel sets the distance model used by the
	// PannerNode. The default value is "inverse".
	SetDistanceModel(model DistanceModelType)

	// RefDistance returns the reference distance for reducing
	// volume as the audio source moves further from the
	// listener. The default value is 1.
	RefDistance() float64

	// SetRefDistance sets the reference distance.
	SetRefDistance(distance float64)

	// MaxDistance returns the maximum distance between the
	// audio source and the listener, after which the volume
	// will not be reduced any further.
	MaxDistance() float64

	// SetMaxDistance sets the maximum distance.
	SetMaxDistance(distance float64)

	// RolloffFactor returns the rolloff factor for reducing
	// volume as the audio source moves further from the
	// listener. The default value is 1.
	RolloffFactor() float64

	// SetRolloffFactor sets the rolloff factor.
	SetRolloffFactor(factor float64)

	// ConeInnerAngle returns the inner angle of the cone in
	// degrees. The default value is 360.
	ConeInnerAngle() float64

	// SetConeInnerAngle sets the inner angle of the cone in
	// degrees.
	SetConeInnerAngle(angle float64)

	// ConeOuterAngle returns the outer angle of the cone in
	// degrees. The default value is 360.
	ConeOuterAngle() float64

	// SetConeOuterAngle sets the outer angle of the cone in
	// degrees.
	SetConeOuterAngle(angle float64)

	// ConeOuterGain returns the gain outside the outer angle
	// of the cone. The default value is 0.
	ConeOuterGain() float64

	// SetConeOuterGain sets the gain outside the outer angle
	// of the cone.
	SetConeOuterGain(gain float64)
}

// StereoPannerNode as described here:
// https://www.w3.org/TR/webaudio-1.1/#StereoPannerNode
type StereoPannerNode interface {
	AudioNode

	// Pan returns an AudioParam representing the left-to-right
	// pan control.
	Pan() AudioParam
}
