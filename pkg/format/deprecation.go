package format

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// Deprecation names a deprecated config key or field and its replacement.
type Deprecation struct {
	// Name is the deprecated field name, or the deprecated key in lower case.
	Name string
	// Replacement is the primary key or the field name to use instead.
	Replacement string
}

// deprecatedFieldPair holds the field indexes of a deprecated field and its
// replacement.
type deprecatedFieldPair struct {
	// replaced describes the deprecated field when another key replaces its
	// keys, or is nil for a field with a `deprecated` tag.
	replaced *FieldInfo
	// replacementField describes the replacement of a replaced field, or is
	// nil for a field with a `deprecated` tag.
	replacementField *FieldInfo
	// mappedValues holds the replacement's value for each mapped value of a
	// replaced field, parsed once, when the replacement holds a scalar. It is
	// nil otherwise, and the mapped value is parsed on each copy instead.
	mappedValues map[string]reflect.Value
	// deprecation names the deprecated field and its replacement.
	deprecation Deprecation
	// values maps each value of a replaced field's keys onto the value the
	// replacement key takes, from its `replacedvalues` tag. It is nil for a
	// field with a `deprecated` tag, or a replaced field without the tag,
	// whose values pass as written.
	values []valueReplacement
	// deprecated is the index of the deprecated field in its struct.
	deprecated int
	// replacement is the index of the field that replaces it.
	replacement int
}

// deprecatedFieldPairs lists the deprecated field pairs of a config struct
// type, in field order.
type deprecatedFieldPairs []deprecatedFieldPair

// valueReplacement maps a value of a replaced key onto the value its
// replacement key takes.
type valueReplacement struct {
	// from is the value of the replaced key, in lower case.
	from string
	// to is the value the replacement key takes.
	to string
}

// Struct tags that mark deprecated config keys and fields.
const (
	// deprecatedKeysTag lists the deprecated keys of a keyed field, separated
	// by commas.
	deprecatedKeysTag = "deprecatedkeys"
	// deprecatedFieldTag marks a deprecated field and names the field that
	// replaces it.
	deprecatedFieldTag = "deprecated"
	// replacedValuesTag maps the values of a field's replaced keys onto the
	// values of the key that replaces them, as from=to pairs separated by
	// commas.
	replacedValuesTag = "replacedvalues"
)

// ErrInvalidDeprecatedField reports a `deprecated` tag that names no usable
// replacement, or a config that is not a pointer to a struct. A usable
// replacement is a direct, exported field of the same type that is neither
// deprecated nor replaced itself.
//
// It also reports these tags:
//   - A `replacedby` tag on a field that is not a keyed string field.
//   - A `replacedby` tag that names no primary key of a field whose own keys
//     are not replaced.
//   - A `replacedvalues` tag that is malformed.
//   - A `replacedvalues` tag that maps a value onto one the replacement cannot
//     hold.
var ErrInvalidDeprecatedField = errors.New("invalid deprecated field")

// ApplyDeprecatedFields copies each deprecated field set in a send's config
// into its replacement, as [SyncDeprecatedFields] does.
//
// The fields move on a copy of the config, which then replaces it. The copy is
// made only when a deprecated field is set, so a send that sets none keeps its
// config off the heap.
//
// A service calls it on the copy it sends with, before applying params.
//
// Parameters:
//   - config: the send's config.
//
// Returns:
//   - []Deprecation: the deprecated fields that are set, sorted by name, or
//     none.
//   - error: the error of [SyncDeprecatedFields]. The config is then
//     unchanged.
func ApplyDeprecatedFields[T any, Ptr configPointer[T]](config *T) ([]Deprecation, error) {
	structValue, pairs, err := deprecatedStruct(Ptr(config))
	if err != nil || !pairs.anySet(structValue) {
		return nil, err
	}

	var deprecations []Deprecation

	err = applyToCopy(config, func(target Ptr) error {
		var syncErr error

		deprecations, syncErr = pairs.sync(reflect.ValueOf(target).Elem())

		return syncErr
	})
	if err != nil {
		return nil, err
	}

	return deprecations, nil
}

// SyncDeprecatedFields copies each deprecated field of config into the field
// that replaces it, so a service reads only the replacement.
//
// A deprecated field carries a `deprecated` tag that names its replacement.
// The replacement must be a direct, exported field of the same type, and it
// cannot be deprecated or replaced itself. The value moves only when the
// deprecated field is set, the replacement holds its zero value, and no
// earlier deprecated field moved into it. A replacement with a non-zero value
// wins. A replacement set to its zero value, such as a bool set
// to false by the URL or the caller, looks unset, so a set deprecated field
// replaces it. The deprecated field keeps the value the caller gave it.
//
// A string field whose keys another key replaces, through a `replacedby` tag,
// is deprecated too. Its keys never set it, so it is set only when it holds
// neither its zero value nor its default in any case. Its value then moves
// into the field of the replacement key, mapped as its `replacedvalues` tag
// says, by the same rule.
//
// Parameters:
//   - config: a pointer to the config struct.
//
// Returns:
//   - []Deprecation: the deprecated fields that are set, sorted by name.
//   - error: [ErrInvalidDeprecatedField] when config is not a pointer to a
//     struct or a tag names no usable replacement. No field is changed then.
//     An error wrapping [ErrInvalidValueForType] for the first replaced
//     field whose value its mapping does not list, or whose value as written
//     its replacement cannot hold. That field is not copied, and every other
//     field still is.
func SyncDeprecatedFields(config types.ServiceConfig) ([]Deprecation, error) {
	structValue, pairs, err := deprecatedStruct(config)
	if err != nil {
		return nil, err
	}

	return pairs.sync(structValue)
}

// deprecatedStruct returns the struct a config points to and the deprecated
// field pairs of its type.
//
// Parameters:
//   - config: a pointer to the config struct.
//
// Returns:
//   - reflect.Value: the struct value.
//   - deprecatedFieldPairs: the pairs of the struct's type.
//   - error: [ErrInvalidDeprecatedField] when config is not a pointer to a
//     struct or a tag names no usable replacement.
func deprecatedStruct(config types.ServiceConfig) (reflect.Value, deprecatedFieldPairs, error) {
	// A nil pointer has no element, so its struct value stays invalid.
	var structValue reflect.Value
	if value := reflect.ValueOf(config); value.Kind() == reflect.Pointer {
		structValue = value.Elem()
	}

	if structValue.Kind() != reflect.Struct {
		// The type alone is formatted, so the config does not move to the heap.
		return structValue, nil, fmt.Errorf("%w: %v is not a pointer to a struct", ErrInvalidDeprecatedField, reflect.TypeOf(config))
	}

	tables := keyTablesOfType(structValue.Type())

	return structValue, tables.pairs, tables.pairsErr
}

// readDeprecatedFieldPairs finds the deprecated fields of a struct type and
// their replacements.
//
// Parameters:
//   - structType: the config struct type.
//   - fields: the field information of the struct type, which the pairs of
//     replaced fields point into.
//
// Returns:
//   - deprecatedFieldPairs: one pair for each field with a `deprecated` or
//     `replacedby` tag, in field order, or nil with an error.
//   - error: [ErrInvalidDeprecatedField] for the first tag that names no
//     usable replacement. A promoted field is rejected, because an embedded
//     pointer on its path can be nil. A deprecated or replaced field is
//     rejected, because chains would depend on field order.
func readDeprecatedFieldPairs(structType reflect.Type, fields []FieldInfo) (deprecatedFieldPairs, error) {
	var pairs deprecatedFieldPairs

	for field := range structType.Fields() {
		if _, replaced := field.Tag.Lookup(replacedByTag); replaced {
			pair, err := replacedFieldPair(structType, fields, field.Index[0])
			if err != nil {
				return nil, err
			}

			pairs = append(pairs, pair)

			continue
		}

		name, tagged := field.Tag.Lookup(deprecatedFieldTag)
		if !tagged {
			continue
		}

		replacement, found := structType.FieldByName(name)
		_, chained := replacement.Tag.Lookup(deprecatedFieldTag)
		_, replaced := replacement.Tag.Lookup(replacedByTag)

		if !found || len(replacement.Index) != 1 || chained || replaced || name == field.Name ||
			!field.IsExported() || !replacement.IsExported() || replacement.Type != field.Type {
			return nil, fmt.Errorf(
				"%w: %s.%s names %q as its replacement",
				ErrInvalidDeprecatedField, structType.Name(), field.Name, name,
			)
		}

		pairs = append(pairs, deprecatedFieldPair{
			deprecation:      Deprecation{Name: field.Name, Replacement: name},
			replaced:         nil,
			replacementField: nil,
			mappedValues:     nil,
			values:           nil,
			deprecated:       field.Index[0],
			replacement:      replacement.Index[0],
		})
	}

	return pairs, nil
}

// anySet reports whether a struct sets any deprecated field of the pairs.
//
// Parameters:
//   - structValue: the struct value.
//
// Returns:
//   - bool: whether a deprecated field holds a value to copy.
func (pairs deprecatedFieldPairs) anySet(structValue reflect.Value) bool {
	return slices.ContainsFunc(pairs, func(p deprecatedFieldPair) bool { return p.isSet(structValue) })
}

// clear sets each field with a `deprecated` tag to its zero value. A field
// whose keys another key replaces is keyed, so it is left alone.
//
// Parameters:
//   - structValue: the settable struct value.
func (pairs deprecatedFieldPairs) clear(structValue reflect.Value) {
	for i := range pairs {
		if pairs[i].replaced == nil {
			structValue.Field(pairs[i].deprecated).SetZero()
		}
	}
}

// move copies the deprecated fields of a struct into their replacements and
// then clears them.
//
// A later sync then has nothing to copy back into a replacement changed after
// the move. A replaced field whose value its mapping does not list is left
// unchanged.
//
// Parameters:
//   - structValue: the addressable struct value.
func (pairs deprecatedFieldPairs) move(structValue reflect.Value) {
	// Up to four assigned replacements fit on the stack.
	var buf [4]int

	assigned := buf[:0]

	for i := range pairs {
		var err error

		_, assigned, err = pairs[i].copy(structValue, assigned)
		if err == nil {
			structValue.Field(pairs[i].deprecated).SetZero()
		}
	}
}

// sync copies the deprecated fields of a struct into their replacements, as
// [SyncDeprecatedFields] describes.
//
// Parameters:
//   - structValue: the addressable struct value.
//
// Returns:
//   - []Deprecation: the deprecated fields that are set, sorted by name.
//   - error: an error wrapping [ErrInvalidValueForType] for the first replaced
//     field whose value cannot be copied. Every other field is still copied.
func (pairs deprecatedFieldPairs) sync(structValue reflect.Value) ([]Deprecation, error) {
	used := []Deprecation{}

	// The pairs are copied in field order, so when two deprecated fields name
	// one replacement, the first one that is set wins. A value its mapping does
	// not list stops no other pair.
	var valueErr error

	// Up to four assigned replacements fit on the stack.
	var buf [4]int

	assigned := buf[:0]

	for i := range pairs {
		var (
			set bool
			err error
		)

		set, assigned, err = pairs[i].copy(structValue, assigned)
		if err != nil {
			if valueErr == nil {
				valueErr = err
			}

			continue
		}

		if set {
			used = append(used, pairs[i].deprecation)
		}
	}

	if valueErr != nil {
		return nil, valueErr
	}

	slices.SortFunc(used, func(a, b Deprecation) int { return strings.Compare(a.Name, b.Name) })

	return used, nil
}

// syncedCopy returns a copy of a struct with its deprecated fields moved into
// their replacements.
//
// The struct is copied only when a deprecated field holds a value. A struct
// with none is returned as it is.
//
// Parameters:
//   - structValue: the struct value, which is not changed. It may be invalid
//     when there are no pairs.
//
// Returns:
//   - reflect.Value: the synced copy, or structValue itself.
func (pairs deprecatedFieldPairs) syncedCopy(structValue reflect.Value) reflect.Value {
	if !pairs.anySet(structValue) {
		return structValue
	}

	synced := reflect.New(structValue.Type()).Elem()
	synced.Set(structValue)
	pairs.move(synced)

	return synced
}

// copy copies the deprecated field into its replacement when the deprecated
// field is set and the replacement holds its zero value and no earlier pair of
// the same sync assigned it.
//
// A replaced field's value is mapped first, and it is set only when it holds
// neither its zero value nor its default in any case. Its value is checked
// against the replacement whether or not it is copied.
//
// Parameters:
//   - structValue: the addressable struct value.
//   - assigned: the indexes of the replacements that earlier pairs of the same
//     sync assigned, so a value mapped onto its zero value still wins over
//     later pairs.
//
// Returns:
//   - bool: whether the deprecated field is set.
//   - []int: assigned, with the replacement added when a replaced field's
//     value was copied into it.
//   - error: an error wrapping [ErrInvalidValueForType] for a replaced field's
//     value that its mapping does not list, or that the replacement cannot
//     hold. Nothing is copied then.
func (p *deprecatedFieldPair) copy(structValue reflect.Value, assigned []int) (bool, []int, error) {
	if !p.isSet(structValue) {
		return false, assigned, nil
	}

	deprecated := structValue.Field(p.deprecated)

	replacement := structValue.Field(p.replacement)
	unset := replacement.IsZero() && !slices.Contains(assigned, p.replacement)

	// The deprecated field holds a non-zero value, so a replacement it is
	// copied into no longer looks unset, and later pairs leave it alone.
	if p.replaced == nil {
		if unset {
			replacement.Set(deprecated)
		}

		return true, assigned, nil
	}

	mapped, err := p.replacedValue(deprecated.String())
	if err != nil {
		return false, assigned, fmt.Errorf("%s: %w", p.deprecation.Name, err)
	}

	parsed, found := p.mappedValues[mapped]
	if !found {
		// A value passed as written, or mapped onto a list, map, or other
		// reference, is parsed into a scratch struct. The tag check cannot know a
		// value passed as written, so this also checks it.
		scratch := reflect.New(structValue.Type()).Elem()
		if valid, err := SetConfigField(scratch, p.replacementField, mapped); !valid || err != nil {
			return false, assigned, fmt.Errorf(
				"%s: %w: %q for %s", p.deprecation.Name, ErrInvalidValueForType, mapped, p.replacementField.Name,
			)
		}

		parsed = scratch.Field(p.replacement)
	}

	if unset {
		replacement.Set(parsed)
		assigned = append(assigned, p.replacement)
	}

	return true, assigned, nil
}

// isSet reports whether the deprecated field holds a value to copy.
//
// A field with a `deprecated` tag is set when it holds a value other than its
// zero value. A replaced field is set when it holds neither its zero value nor
// its default in any case, since its keys never set it.
//
// Parameters:
//   - structValue: the struct value.
//
// Returns:
//   - bool: true when the deprecated field is set.
func (p *deprecatedFieldPair) isSet(structValue reflect.Value) bool {
	deprecated := structValue.Field(p.deprecated)
	if deprecated.IsZero() {
		return false
	}

	return p.replaced == nil || !equalFoldSameLength(deprecated.String(), p.replaced.DefaultValue)
}

// replacedValue returns the value that the replacement key takes for a value
// of a replaced field's keys.
//
// The value matches its mapping in any case, but only at the mapped value's
// byte length, so a look-alike such as the long s in httpſ does not match
// https. A field without a mapping passes the value as written.
//
// Parameters:
//   - value: the value of a key that the replacement key replaces.
//
// Returns:
//   - string: the value for the replacement key.
//   - error: an error wrapping [ErrInvalidValueForType] that lists the
//     accepted values, for a value the mapping does not list.
func (p *deprecatedFieldPair) replacedValue(value string) (string, error) {
	if p.values == nil {
		return value, nil
	}

	for _, replacement := range p.values {
		if equalFoldSameLength(replacement.from, value) {
			return replacement.to, nil
		}
	}

	accepted := make([]string, 0, len(p.values))
	for _, replacement := range p.values {
		accepted = append(accepted, replacement.from)
	}

	return "", fmt.Errorf("%w: %q (accepted: %s)", ErrInvalidValueForType, value, strings.Join(accepted, ", "))
}

// replacedFieldPair pairs a field whose keys another key replaces with the
// field of that key.
//
// Parameters:
//   - structType: the config struct type.
//   - fields: the field information of the struct type.
//   - index: the index of the replaced field in the struct.
//
// Returns:
//   - deprecatedFieldPair: the pair.
//   - error: an error wrapping [ErrInvalidDeprecatedField] for a tag that it
//     reports, or nil.
func replacedFieldPair(structType reflect.Type, fields []FieldInfo, index int) (deprecatedFieldPair, error) {
	var replaced, replacement *FieldInfo

	for i := range fields {
		if fields[i].index == index {
			replaced = &fields[i]
		}
	}

	if replaced != nil {
		for i := range fields {
			if fields[i].replaces(replaced) {
				replacement = &fields[i]
			}
		}
	}

	name := structType.Field(index).Name

	// The field information leaves out unexported and deprecated fields.
	switch {
	case replaced == nil || len(replaced.Keys) == 0:
		return deprecatedFieldPair{}, fmt.Errorf("%w: %s.%s is not a keyed config field", ErrInvalidDeprecatedField, structType.Name(), name)
	case replaced.Type.Kind() != reflect.String:
		return deprecatedFieldPair{}, fmt.Errorf("%w: %s.%s is not a string field", ErrInvalidDeprecatedField, structType.Name(), name)
	case replacement == nil:
		return deprecatedFieldPair{}, fmt.Errorf(
			"%w: %s.%s names %q as its replacement key",
			ErrInvalidDeprecatedField, structType.Name(), name, replaced.replacedBy,
		)
	default:
	}

	var values []valueReplacement

	if tag, tagged := structType.Field(index).Tag.Lookup(replacedValuesTag); tagged {
		var valid bool
		if values, valid = parseReplacedValues(tag); !valid {
			return deprecatedFieldPair{}, fmt.Errorf(
				"%w: %s.%s has a replacedvalues tag that is not from=to pairs",
				ErrInvalidDeprecatedField, structType.Name(), name,
			)
		}
	}

	mappedValues, err := parseReplacedValuesInto(structType, name, values, replacement)
	if err != nil {
		return deprecatedFieldPair{}, err
	}

	return deprecatedFieldPair{
		deprecation:      Deprecation{Name: name, Replacement: replacement.Name},
		replaced:         replaced,
		replacementField: replacement,
		mappedValues:     mappedValues,
		values:           values,
		deprecated:       index,
		replacement:      replacement.index,
	}, nil
}

// parseReplacedValues reads a `replacedvalues` tag.
//
// Parameters:
//   - tag: from=to pairs separated by commas, such as "http=yes,https=no".
//
// Returns:
//   - []valueReplacement: the pairs in tag order, each from value in lower
//     case.
//   - bool: false when a pair has no equals sign or an empty from value.
func parseReplacedValues(tag string) ([]valueReplacement, bool) {
	pairs := strings.Split(tag, ",")
	values := make([]valueReplacement, 0, len(pairs))

	for _, pair := range pairs {
		from, to, found := strings.Cut(pair, "=")
		if !found || from == "" {
			return nil, false
		}

		values = append(values, valueReplacement{from: strings.ToLower(from), to: to})
	}

	return values, true
}

// parseReplacedValuesInto parses each mapped value of a replaced field as the
// replacement's type.
//
// Parameters:
//   - structType: the config struct type.
//   - name: the name of the replaced field.
//   - values: the replaced field's value mapping, or nil.
//   - replacement: the field of the replacement key.
//
// Returns:
//   - map[string]reflect.Value: the parsed value of each mapped value, or nil
//     for a field without a mapping or a replacement that holds a list, map,
//     or other reference, whose values no two configs may share.
//   - error: an error wrapping [ErrInvalidDeprecatedField] for a mapped value
//     that does not parse into the replacement, or nil.
func parseReplacedValuesInto(
	structType reflect.Type, name string, values []valueReplacement, replacement *FieldInfo,
) (map[string]reflect.Value, error) {
	var parsed map[string]reflect.Value

	for _, value := range values {
		scratch := reflect.New(structType).Elem()
		if valid, err := SetConfigField(scratch, replacement, value.to); !valid || err != nil {
			return nil, fmt.Errorf(
				"%w: %s.%s maps %q onto %q, which %s cannot hold",
				ErrInvalidDeprecatedField, structType.Name(), name, value.from, value.to, replacement.Name,
			)
		}

		if isScalarKind(replacement.Type.Kind()) {
			if parsed == nil {
				parsed = make(map[string]reflect.Value, len(values))
			}

			parsed[value.to] = scratch.Field(replacement.index)
		}
	}

	return parsed, nil
}

// enumsOf returns the enum formatters of a config struct type.
//
// Parameters:
//   - structType: the config struct type.
//
// Returns:
//   - map[string]types.EnumFormatter: the formatters of a new config of the
//     type, or nil when a pointer to it is not a [types.Enummer].
func enumsOf(structType reflect.Type) map[string]types.EnumFormatter {
	if enummer, isEnummer := reflect.TypeAssert[types.Enummer](reflect.New(structType)); isEnummer {
		return enummer.Enums()
	}

	return nil
}
