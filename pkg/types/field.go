package types

// Field is a key and value pair of extra data on a message item.
type Field struct {
	// Key names the field.
	Key string
	// Value is the value of the field.
	Value string
}
