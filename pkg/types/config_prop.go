package types

// ConfigProp is implemented by the type of a config field that reads and writes
// its own text.
type ConfigProp interface {
	// SetFromProp sets the receiver from its string representation.
	//
	// Parameters:
	//   - propValue: the string representation, such as a service URL query
	//     value.
	//
	// Returns:
	//   - error: an error when propValue is not a valid representation.
	SetFromProp(propValue string) error
	// GetPropValue returns the string representation of the receiver.
	//
	// Returns:
	//   - string: the string representation.
	//   - error: an error when the receiver has no valid representation.
	GetPropValue() (string, error)
}
