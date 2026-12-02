package format

import (
	"reflect"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tablesFirstUseConfig is a config that only TestKeyTablesOfFirstUse reads
// tables for, so its tables are built by that test's own calls.
type tablesFirstUseConfig struct {
	urlStub

	// Name is a keyed string with a default.
	Name string `default:"shoutrrr" key:"name"`
}

// TestKeyTablesFieldIsDefault verifies that a value is compared with the
// default as the formatter prints it.
func TestKeyTablesFieldIsDefault(t *testing.T) {
	t.Parallel()

	tables := keyTablesOfType(reflect.TypeFor[spelledDefaultsConfig]())

	// tests lists keys and values with whether each value is the default.
	tests := []struct {
		name  string
		key   string
		value string
		want  bool
	}{
		{name: "bool default in lowercase", key: "enabled", value: "Yes", want: true},
		{name: "bool other value", key: "enabled", value: "No", want: false},
		{name: "bool default spelled as false", key: "quiet", value: "No", want: true},
		{name: "enum default in lowercase", key: "level", value: "High", want: true},
		{name: "enum other value", key: "level", value: "Low", want: false},
		{name: "int default with a sign", key: "retries", value: "3", want: true},
		{name: "string default as written", key: "name", value: "Shoutrrr", want: true},
		{name: "string default in another case", key: "name", value: "shoutrrr", want: false},
		{name: "default that does not parse, as written", key: "broken", value: "NaN", want: true},
		{name: "default that does not parse, other value", key: "broken", value: "0", want: false},
		{name: "no default, zero value", key: "plain", value: "No", want: true},
		{name: "no default, other value", key: "plain", value: "Yes", want: false},
		{name: "no default, empty value", key: "plain", value: "", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tables.fieldIsDefault(tables.keyFields[tt.key], tt.value))
		})
	}
}

// TestKeyTablesShared verifies that every resolver for one config type shares
// the type's tables, including the copies Bind returns.
func TestKeyTablesShared(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&spelledDefaultsConfig{})
	other := NewPropKeyResolver(&spelledDefaultsConfig{Name: "other"})
	bound := resolver.Bind(&spelledDefaultsConfig{})

	assert.Same(t, resolver.tables, other.tables)
	assert.Same(t, resolver.tables, bound.tables)
	assert.Same(t, NewPropKeyResolver(&valueKeyedConfig{}).tables, NewPropKeyResolver(valueKeyedConfig{}).tables,
		"a config given by value has its type's tables")
}

// TestKeyTablesOfFirstUse verifies that concurrent first calls for a config
// type all get the one set of tables that stays stored for the type.
func TestKeyTablesOfFirstUse(t *testing.T) {
	t.Parallel()

	const workers = 16

	// A repeated run, such as with -count=2, starts with the tables stored by
	// the run before. Only this test reads this type, so clearing it is safe.
	keyTablesByType.Delete(reflect.TypeFor[tablesFirstUseConfig]())

	var wg sync.WaitGroup

	results := make([]*keyTables, workers)

	for i := range workers {
		wg.Go(func() {
			results[i] = keyTablesOfType(reflect.TypeFor[tablesFirstUseConfig]())
		})
	}

	wg.Wait()

	cached, found := keyTablesByType.Load(reflect.TypeFor[tablesFirstUseConfig]())
	require.True(t, found, "the first calls should store the tables")

	for i := range workers {
		assert.Same(t, cached, results[i], "call %d", i)
	}

	assert.Equal(t, []string{"name"}, results[0].keys)
	assert.Same(t, cached, keyTablesOfType(reflect.TypeFor[tablesFirstUseConfig]()), "a later call should reuse the stored tables")
}

// TestKeyTablesOfTypeWithoutStruct verifies that a type that is not a struct,
// or no type, gets tables that know no keys instead of panicking.
func TestKeyTablesOfTypeWithoutStruct(t *testing.T) {
	t.Parallel()

	assert.Same(t, &noKeyTables, keyTablesOfType(nil))
	assert.Same(t, &noKeyTables, keyTablesOfType(reflect.TypeFor[string]()))
}
