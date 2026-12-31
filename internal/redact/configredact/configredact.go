package configredact

import (
	"github.com/nicholas-fedor/shoutrrr/pkg/format"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// configPointer is a pointer to a service's config struct.
type configPointer[T any] interface {
	*T
	types.ServiceConfig
}

// Secrets returns the value of each config field with a `sensitive:"true"` tag, as text.
// A map or a list with the tag gives each of its values.
//
// It is meant for a send that failed. It reads a copy of the config, because reading the
// fields moves the config to the heap, which would cost every send an allocation.
//
// Parameters:
//   - config: the send's config.
//
// Returns:
//   - []string: the values, which can be empty.
func Secrets[T any, Ptr configPointer[T]](config *T) []string {
	copied := *config

	var secrets []string

	for _, node := range format.GetConfigFormat(Ptr(&copied)).Items {
		if node.Field().Sensitive {
			secrets = appendValues(secrets, node)
		}
	}

	return secrets
}

// appendValues adds the values that a node of the config holds.
//
// Parameters:
//   - values: the values so far.
//   - node: the node.
//
// Returns:
//   - []string: values with those of the node.
func appendValues(values []string, node format.Node) []string {
	switch node := node.(type) {
	case *format.ValueNode:
		return append(values, node.Value)
	case *format.ContainerNode:
		for _, item := range node.Items {
			values = appendValues(values, item)
		}

		return values
	default:
		return values
	}
}
