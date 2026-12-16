package types

// Generator is the interface for tools that generate service configurations from a user dialog.
type Generator interface {
	// Generate creates a configuration for a service, usually through a dialog
	// with the user.
	//
	// Parameters:
	//   - service: the service to configure. A generator built for one service
	//     rejects any other.
	//   - props: settings from the user by name, matched in any case. Their
	//     meaning depends on the generator.
	//   - args: extra arguments. Their meaning depends on the generator.
	//
	// Returns:
	//   - ServiceConfig: the generated configuration.
	//   - error: the generation failure, or nil on success. A rejected prop
	//     wraps [ErrInvalidProp]. Rejected args wrap [ErrInvalidArgs]. A
	//     service the generator cannot configure wraps [ErrUnsupportedService].
	Generate(service Service, props map[string]string, args []string) (ServiceConfig, error)
}
