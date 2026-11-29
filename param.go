package crossal

// AudioParam as described here:
// https://www.w3.org/TR/webaudio-1.1/#AudioParam
type AudioParam interface {

	// Value returns the current value of the parameter.
	Value() float32

	// SetValue sets the value of the parameter.
	SetValue(value float32)

	// DefaultValue returns the default value of the parameter.
	DefaultValue() float32

	// MinValue returns the minimum possible value of the
	// parameter.
	MinValue() float32

	// MaxValue returns the maximum possible value of the
	// parameter.
	MaxValue() float32

	// SetValueAtTime schedules a value change at the specified
	// time.
	SetValueAtTime(value float32, startTime float64)

	// LinearRampToValueAtTime schedules a linear ramp to the
	// specified value ending at the specified time.
	LinearRampToValueAtTime(value float32, endTime float64)

	// ExponentialRampToValueAtTime schedules an exponential ramp
	// to the specified value ending at the specified time.
	ExponentialRampToValueAtTime(value float32, endTime float64)

	// SetTargetAtTime schedules an exponential approach to the
	// target value starting at the specified time.
	SetTargetAtTime(target float32, startTime float64, timeConstant float32)

	// CancelScheduledValues cancels all scheduled value changes
	// at and after the specified time.
	CancelScheduledValues(cancelTime float64)

	// CancelAndHoldAtTime cancels scheduled values at the
	// specified time and holds the computed value at that time.
	CancelAndHoldAtTime(cancelTime float64)
}
