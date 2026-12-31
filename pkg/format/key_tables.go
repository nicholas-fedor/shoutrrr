package format

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// keyTables holds the keys of a config struct type, the fields they set, the
// fields' defaults, and the type's deprecated field pairs.
//
// They depend only on the type, so they are read once for each type and every
// resolver for the type shares them. They are only read after they are built,
// so concurrent sends can share them.
type keyTables struct {
	// keyFields maps each key and deprecated key, in lower case, to the field
	// it sets. A key that another key replaces maps to the replacement's field.
	keyFields map[string]*FieldInfo
	// replacedKeys maps each key that another key replaces, in lower case, to
	// its field's pair, whose mapping turns the key's values into the
	// replacement's. It is nil for a config without replaced keys.
	replacedKeys map[string]*deprecatedFieldPair
	// deprecatedKeys maps each deprecated key to the primary key of its field.
	deprecatedKeys map[string]string
	// keys lists every key and deprecated key in lower case, sorted.
	keys []string
	// fields lists each keyed field once, sorted by field name.
	fields []*FieldInfo
	// sensitive lists each field with a `sensitive:"true"` tag, keyed or not,
	// sorted by field name.
	sensitive []*FieldInfo
	// pairs lists a pair for each deprecated or replaced field, in field
	// order. It is nil when a tag names no usable replacement.
	pairs deprecatedFieldPairs
	// pairsErr reports the first deprecated or replaced field, in field order,
	// whose tag names no usable replacement, or is nil.
	pairsErr error
	// defaults holds the config's default values.
	defaults configDefaults
}

// configDefaults is a config holding the default value of each keyed field.
type configDefaults struct {
	// err is the parse error of the first field, by field name, whose default
	// tag does not parse.
	err error
	// printed maps each field whose default parses to its default as the
	// formatter prints it. A field whose default tag does not parse is left
	// out, so it never holds its default.
	printed map[*FieldInfo]string
	// value is the config struct, with each keyed field set to its default and
	// a field without a default tag left at its zero value.
	value reflect.Value
	// copied lists the fields whose default is copied from value.
	copied []*FieldInfo
	// parsed lists the fields whose default holds a list, map, or other
	// reference. Their default is parsed again for each config, so no config
	// shares memory with value.
	parsed []*FieldInfo
}

// keyTablesByType maps each config struct type to its *keyTables.
var keyTablesByType sync.Map

// noKeyTables are the tables of no config type. They know no keys, so every
// key is unknown and no field holds a default.
var noKeyTables keyTables

// boundKeyTables returns the key tables of the config a resolver is bound to.
//
// Parameters:
//   - confValue: the config's struct value, which is not valid for a nil
//     config or a nil pointer.
//
// Returns:
//   - *keyTables: the tables of the config's type, or tables that know no
//     keys when there is no config.
func boundKeyTables(confValue reflect.Value) *keyTables {
	if !confValue.IsValid() {
		return &noKeyTables
	}

	return keyTablesOfType(confValue.Type())
}

// settableKeyTables returns the key tables of a config whose fields can be
// set.
//
// Parameters:
//   - config: the config, which may be nil.
//
// Returns:
//   - *keyTables: the tables of the config's struct type, or tables that know
//     no keys when config is not a non-nil pointer to a struct, such as nil, a
//     nil pointer, or a struct passed by value.
func settableKeyTables(config types.ServiceConfig) *keyTables {
	value := reflect.ValueOf(config)
	if value.Kind() != reflect.Pointer || value.IsNil() {
		return &noKeyTables
	}

	return keyTablesOfType(value.Type().Elem())
}

// keyTablesOfType returns the key tables of a config struct type, building
// them on first use.
//
// Parameters:
//   - configType: the config struct type, or nil.
//
// Returns:
//   - *keyTables: the tables, or tables that know no keys when configType is
//     nil or not a struct.
func keyTablesOfType(configType reflect.Type) *keyTables {
	// The map holds only struct types, so its lookup comes first and the
	// type is checked only on a miss.
	cached, _ := keyTablesByType.Load(configType)
	if tables, found := cached.(*keyTables); found {
		return tables
	}

	if configType == nil || configType.Kind() != reflect.Struct {
		return &noKeyTables
	}

	// Concurrent first calls build equal tables, and every caller gets the one
	// stored first.
	stored, _ := keyTablesByType.LoadOrStore(configType, newKeyTables(configType))

	return stored.(*keyTables) //nolint:errcheck,forcetypeassert // The map holds only *keyTables.
}

// newKeyTables reads the key tables of a config struct type from its tags, as
// [NewPropKeyResolver] describes, and builds the fields' defaults and the
// deprecated field pairs that [SyncDeprecatedFields] copies.
//
// The enum formatters come from a new config of the type, so a config's Enums
// must depend only on its type.
//
// Parameters:
//   - configType: the config struct type.
//
// Returns:
//   - *keyTables: the tables.
func newKeyTables(configType reflect.Type) *keyTables {
	infos := getStructFieldInfo(configType, enumsOf(configType))
	slices.SortFunc(infos, func(a, b FieldInfo) int { return strings.Compare(a.Name, b.Name) })

	tables := &keyTables{
		keyFields:      make(map[string]*FieldInfo, len(infos)),
		replacedKeys:   nil,
		deprecatedKeys: map[string]string{},
		keys:           make([]string, 0, len(infos)),
		fields:         make([]*FieldInfo, 0, len(infos)),
		sensitive:      nil,
		pairs:          nil,
		pairsErr:       nil,
		defaults:       configDefaults{err: nil, printed: nil, value: reflect.Value{}, copied: nil, parsed: nil},
	}

	tables.pairs, tables.pairsErr = readDeprecatedFieldPairs(configType, infos)

	for i := range infos {
		field := &infos[i]
		if field.Sensitive {
			tables.sensitive = append(tables.sensitive, field)
		}

		if len(field.Keys) == 0 {
			continue // Skip fields without explicit 'key' tags
		}

		// A replaced field is listed for its default. Its keys set the field of
		// the key that replaces them, so they are added from its pair once every
		// field is read. A field whose tag names no usable key has no pair, so
		// its keys stay unknown.
		if field.replaced {
			tables.fields = append(tables.fields, field)

			continue
		}

		keyCount := len(tables.keys)

		for _, key := range field.Keys {
			key = strings.ToLower(key)
			if key != "" {
				tables.keys = append(tables.keys, key)
				tables.keyFields[key] = field
			}
		}

		for _, key := range field.DeprecatedKeys {
			if key != "" {
				tables.keys = append(tables.keys, key)
				tables.keyFields[key] = field
				tables.deprecatedKeys[key] = field.Keys[0]
			}
		}

		// A field whose keys are all empty, as from key:"", has no key to set.
		if len(tables.keys) > keyCount {
			tables.fields = append(tables.fields, field)
		}
	}

	for i := range tables.pairs {
		if tables.pairs[i].replaced != nil {
			tables.addReplacedKeys(&tables.pairs[i])
		}
	}

	slices.Sort(tables.keys)
	tables.defaults.build(configType, tables.fields)

	return tables
}

// addReplacedKeys adds the keys and deprecated keys of a field that another
// key replaces, each setting the replacement's field.
//
// Parameters:
//   - pair: the replaced field's pair, whose tags are usable.
func (t *keyTables) addReplacedKeys(pair *deprecatedFieldPair) {
	field, replacement := pair.replaced, pair.replacementField

	if t.replacedKeys == nil {
		t.replacedKeys = map[string]*deprecatedFieldPair{}
	}

	for _, fieldKeys := range [][]string{field.Keys, field.DeprecatedKeys} {
		for _, key := range fieldKeys {
			if key != "" {
				t.keys = append(t.keys, key)
				t.keyFields[key] = replacement
				t.replacedKeys[key] = pair
				t.deprecatedKeys[key] = replacement.Keys[0]
			}
		}
	}
}

// applyParams updates a config from the send params under keys, as
// [PropKeyResolver.UpdateConfigFromParams] describes.
//
// Parameters:
//   - confValue: the config struct value to update.
//   - params: the send params.
//   - keys: the keys of params to apply. The function reorders them.
//   - payloadKeys: the param keys that fill the payload instead of the config.
//
// Returns:
//   - error: an error wrapping [ErrConflictingKeys] for one key in two
//     spellings, or the first unknown key or value error. The error names
//     its key.
func (t *keyTables) applyParams(confValue reflect.Value, params types.Params, keys, payloadKeys []string) error {
	slices.Sort(keys)

	var first func(string) bool
	if len(t.deprecatedKeys) > 0 {
		first = t.isDeprecated
	}

	return applyKeys(keys, t.keys, paramKeySource, first, func(key, lower string) error {
		if t.isUndeclaredReserved(lower) || slices.Contains(payloadKeys, key) {
			return nil
		}

		return t.set(confValue, lower, params[key])
	})
}

// fieldIsDefault reports whether a formatted value is the default of a field.
//
// The value matches the default as written in its tag, or as the formatter
// prints it, so a bool default of "yes" matches "Yes" and an enum default of
// "high" matches "High". A field without a default tag, or with an empty one,
// defaults to its zero value, as [PropKeyResolver.SetDefaultProps] sets it, so
// "0" and "No" match it.
//
// Parameters:
//   - field: the field to check.
//   - value: the formatted value.
//
// Returns:
//   - bool: whether value is the field's default.
func (t *keyTables) fieldIsDefault(field *FieldInfo, value string) bool {
	if field.DefaultValue == value {
		return true
	}

	printed, valid := t.defaults.printed[field]

	return valid && printed == value
}

// isDeprecated reports whether a key is a deprecated key.
//
// Parameters:
//   - lower: the key in lower case.
//
// Returns:
//   - bool: true for a deprecated key.
func (t *keyTables) isDeprecated(lower string) bool {
	_, found := t.deprecatedKeys[lower]

	return found
}

// isUndeclaredReserved reports whether key is a reserved param that the config does
// not declare.
//
// Parameters:
//   - key: the param key in lower case.
//
// Returns:
//   - bool: true when the param should be skipped.
func (t *keyTables) isUndeclaredReserved(key string) bool {
	if _, declared := t.keyFields[key]; declared {
		return false
	}

	switch key {
	case types.TitleKey, types.MessageKey, types.LevelKey, types.TimestampKey:
		return true
	default:
		return false
	}
}

// set sets the value of a target struct tagged with the corresponding key.
//
// A key that another key replaces sets the replacement's field to its mapped
// value. The fields whose keys the set field's key replaces are reset to their
// defaults.
//
// Parameters:
//   - target: the config struct value to set.
//   - key: the property key in lower case.
//   - value: the formatted property value.
//
// Returns:
//   - error: an error wrapping [ErrInvalidConfigKey] that lists the valid
//     keys, an error wrapping [ErrInvalidValueForType], or the value's parse
//     error, or nil.
func (t *keyTables) set(target reflect.Value, key, value string) error {
	field, found := t.keyFields[key]
	if !found {
		return fmt.Errorf("%w: %v (valid keys: %v)", ErrInvalidConfigKey, key, t.keys)
	}

	if pair, isReplaced := t.replacedKeys[key]; isReplaced {
		mapped, err := pair.replacedValue(value)
		if err != nil {
			return err
		}

		value = mapped
	}

	valid, err := SetConfigField(target, field, value)
	if !valid && err == nil {
		return ErrInvalidValueForType
	}

	if err != nil {
		return err
	}

	// A pair with a `deprecated` tag has no replacement field, so only the
	// pairs of fields whose keys this field's key replaces match.
	for i := range t.pairs {
		if t.pairs[i].replacementField != field {
			continue
		}

		replaced := t.pairs[i].replaced

		if replaced.DefaultValue == "" {
			replaced.value(target).SetZero()

			continue
		}

		// A default that does not parse is reported by SetDefaultProps.
		_, _ = SetConfigField(target, replaced, replaced.DefaultValue) //nolint:errcheck // SetDefaultProps reports it.
	}

	return nil
}

// build sets each keyed field of a new config of configType to its default.
//
// A field without a default tag, or with an empty one, keeps its zero value. A
// field whose default tag does not parse is left unprinted, and the first
// one's parse error is kept. Each valid field is printed, and listed as copied
// or parsed by whether its default can be copied without sharing memory.
//
// Parameters:
//   - configType: the config struct type.
//   - fields: the keyed fields of the config, each once, sorted by field name.
func (d *configDefaults) build(configType reflect.Type, fields []*FieldInfo) {
	d.value = reflect.New(configType).Elem()
	d.printed = make(map[*FieldInfo]string, len(fields))

	for _, field := range fields {
		var err error

		if field.DefaultValue != "" {
			var valid bool

			valid, err = SetConfigField(d.value, field, field.DefaultValue)
			if err == nil && !valid {
				err = ErrInvalidValueForType
			}
		}

		switch {
		case err != nil:
			d.err = cmp.Or(d.err, err)

			continue
		case field.DefaultValue == "" || isScalarKind(field.Type.Kind()):
			d.copied = append(d.copied, field)
		default:
			d.parsed = append(d.parsed, field)
		}

		if printed, printErr := GetConfigFieldString(d.value, field); printErr == nil {
			d.printed[field] = printed
		}
	}
}
