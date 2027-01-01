package format

import (
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/shoutrrr/pkg/services/standard"
	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// titledConfig is a minimal service config that declares the reserved title key.
type titledConfig struct {
	standard.EnumlessConfig

	// Title is the notification title.
	Title string `default:"" key:"title"`
}

// spelledDefaultsConfig declares defaults spelled differently from how the
// formatter prints the values.
type spelledDefaultsConfig struct {
	// Enabled is a bool whose default is spelled in lowercase.
	Enabled bool `default:"yes" key:"enabled"`
	// Quiet is a bool whose default is spelled as false.
	Quiet bool `default:"false" key:"quiet"`
	// Level is an enum whose default is spelled in lowercase.
	Level int `default:"high" key:"level"`
	// Retries is an int whose default has a sign.
	Retries int `default:"+3" key:"retries"`
	// Name is a string whose default is compared as written.
	Name string `default:"Shoutrrr" key:"name"`
	// Broken has a default that does not parse.
	Broken int `default:"NaN" key:"broken"`
	// Plain has no default.
	Plain bool `key:"plain"`
	// Delay has a primary key and an alias.
	Delay string `key:"delay,in"`
}

// resolvingConfig is a service config that resolves its own query keys.
type resolvingConfig struct {
	standard.EnumlessConfig
}

// valueKeyedConfig is a service config whose methods take it by value, so it
// can be passed as a value whose fields cannot be set.
type valueKeyedConfig struct {
	// Name is a keyed string.
	Name string `key:"name"`
}

// Test variables.
var (
	// spelledLevels formats the Level field of spelledDefaultsConfig.
	spelledLevels = CreateEnumFormatter([]string{"Low", "High"})
	// appliedSink keeps the config the allocation test applies params to, so
	// the test measures that config.
	appliedSink testStruct
)

// TestNewPropKeyResolver verifies that the resolver lists the keys of keyed
// fields, aliases included, in sorted order.
func TestNewPropKeyResolver(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&spelledDefaultsConfig{})

	assert.Equal(t,
		[]string{"broken", "delay", "enabled", "in", "level", "name", "plain", "quiet", "retries"},
		resolver.QueryFields())
	assert.Equal(t, []string{"duration", "signed", "str", "testenum"}, func() []string {
		resolver := NewPropKeyResolver(&testStruct{})

		return resolver.QueryFields()
	}())
}

// TestPropKeyResolverWithoutConfig verifies that a resolver bound to a nil
// config, or a nil pointer, knows no keys. Its Set reports an unknown key
// instead of writing to a config that is not there, and a nil pointer given to
// SetDefaultProps has no fields to set.
func TestPropKeyResolverWithoutConfig(t *testing.T) {
	t.Parallel()

	var nilConfig *deprecatedConfig

	made := NewPropKeyResolver(&deprecatedConfig{})
	require.NoError(t, made.Set("skipverify", "yes"))

	resolvers := map[string]PropKeyResolver{
		"nil":                  NewPropKeyResolver(nil),
		"nil pointer":          NewPropKeyResolver(nilConfig),
		"bound to nil pointer": made.Bind(nilConfig),
	}

	for name, resolver := range resolvers {
		assert.Empty(t, resolver.QueryFields(), name)
		require.ErrorIs(t, resolver.Set("insecure", "yes"), ErrInvalidConfigKey, name)
		require.NoError(t, resolver.SetDefaultProps(nil), name)
	}

	require.NoError(t, made.SetDefaultProps(nilConfig))
}

// TestGetConfigQueryResolver verifies that a config that resolves its own
// keys is used as its resolver, and that any other config gets a
// [PropKeyResolver].
func TestGetConfigQueryResolver(t *testing.T) {
	t.Parallel()

	own := &resolvingConfig{}
	assert.Same(t, own, GetConfigQueryResolver(own))

	resolver, ok := GetConfigQueryResolver(&testStruct{}).(*PropKeyResolver)
	require.True(t, ok)
	assert.Equal(t, []string{"duration", "signed", "str", "testenum"}, resolver.QueryFields())
}

// TestPropKeyResolverQueryFieldsCopy verifies that QueryFields returns a new
// slice each time. Every resolver for a config type shares its keys, so a
// caller that changes the slice must not change them.
func TestPropKeyResolverQueryFieldsCopy(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&testStruct{})
	other := NewPropKeyResolver(&testStruct{})

	fields := resolver.QueryFields()
	fields[0] = "changed"

	assert.Equal(t, []string{"duration", "signed", "str", "testenum"}, other.QueryFields())
}

// TestPropKeyResolverBind verifies that a bound resolver reads and writes the
// new config, leaves the original resolver's config alone, and shares the
// record of deprecated keys with the original.
func TestPropKeyResolverBind(t *testing.T) {
	t.Parallel()

	first := &testStruct{Str: "first"}
	second := &testStruct{Str: "second"}

	resolver := NewPropKeyResolver(first)
	bound := resolver.Bind(second)

	value, err := bound.Get("str")
	require.NoError(t, err)
	assert.Equal(t, "second", value)

	require.NoError(t, bound.Set("str", "changed"))
	assert.Equal(t, "changed", second.Str)
	assert.Equal(t, "first", first.Str)

	// The copy shares the record of deprecated keys with the original.
	deprecated := NewPropKeyResolver(&deprecatedConfig{})
	boundDeprecated := deprecated.Bind(&deprecatedConfig{})

	require.NoError(t, boundDeprecated.Set("insecure", "yes"))

	want := []Deprecation{{Name: "insecure", Replacement: "skipverify"}}
	assert.Equal(t, want, deprecated.DeprecatedKeys())

	// A copy bound to a nil pointer knows no keys, but it still reports the
	// shared record with each key's replacement.
	var nilConfig *deprecatedConfig

	boundNil := deprecated.Bind(nilConfig)
	assert.Equal(t, want, boundNil.DeprecatedKeys())
}

// TestPropKeyResolverGet verifies that a value is read by its key in any case
// and that an unknown key fails with [ErrInvalidConfigKey].
func TestPropKeyResolverGet(t *testing.T) {
	t.Parallel()

	config := &testStruct{Str: "value", TestEnum: 1}
	resolver := NewPropKeyResolver(config)

	value, err := resolver.Get("STR")
	require.NoError(t, err)
	assert.Equal(t, "value", value)

	value, err = resolver.Get("testenum")
	require.NoError(t, err)
	assert.Equal(t, "Foo", value)

	_, err = resolver.Get("unknown")
	require.ErrorIs(t, err, ErrInvalidConfigKey)
}

// TestPropKeyResolverSet verifies that a value is set by its key in any case,
// that an invalid value fails with the parse error, and that an unknown key
// fails with [ErrInvalidConfigKey], listing the valid keys.
func TestPropKeyResolverSet(t *testing.T) {
	t.Parallel()

	config := &testStruct{}
	resolver := NewPropKeyResolver(config)

	require.NoError(t, resolver.Set("Signed", "7"))
	assert.Equal(t, 7, config.Signed)

	require.ErrorIs(t, resolver.Set("signed", "seven"), ErrParseIntFailed)
	assert.Equal(t, 7, config.Signed)

	err := resolver.Set("unknown", "x")
	require.ErrorIs(t, err, ErrInvalidConfigKey)
	require.ErrorContains(t, err, "valid keys: [duration signed str testenum]")
}

// TestPropKeyResolverKeepsDefault verifies that a property keeps its default
// only when the config holds the default value and the params do not set the
// property under any of its keys, in any case, even to the default value.
// Each row runs with a resolver from NewPropKeyResolver and with the zero
// value that a service built without Initialize holds. The zero value reads
// the keys and defaults from the config's type.
func TestPropKeyResolverKeepsDefault(t *testing.T) {
	t.Parallel()

	resolvers := map[string]*PropKeyResolver{
		"NewPropKeyResolver": new(NewPropKeyResolver(&spelledDefaultsConfig{})),
		"zero value":         {},
	}

	tests := map[string]struct {
		config *spelledDefaultsConfig
		params *types.Params
		key    string
		want   bool
	}{
		"default without params": {
			config: &spelledDefaultsConfig{Retries: 3}, params: nil, key: "retries", want: true,
		},
		"default with params for another key": {
			config: &spelledDefaultsConfig{Retries: 3}, params: &types.Params{"name": "x"}, key: "retries", want: true,
		},
		"configured value": {
			config: &spelledDefaultsConfig{Retries: 5}, params: nil, key: "retries", want: false,
		},
		"param set to the default": {
			config: &spelledDefaultsConfig{Retries: 3}, params: &types.Params{"retries": "3"}, key: "retries", want: false,
		},
		"param key in another case": {
			config: &spelledDefaultsConfig{Retries: 3}, params: &types.Params{"RETRIES": "3"}, key: "retries", want: false,
		},
		"param under an alias": {
			config: &spelledDefaultsConfig{}, params: &types.Params{"in": ""}, key: "delay", want: false,
		},
		"unknown key": {
			config: &spelledDefaultsConfig{}, params: nil, key: "unknown", want: false,
		},
	}

	for resolverName, resolver := range resolvers {
		for name, tc := range tests {
			t.Run(resolverName+"/"+name, func(t *testing.T) {
				t.Parallel()

				assert.Equal(t, tc.want, resolver.KeepsDefault(tc.config, tc.params, tc.key))
			})
		}
	}
}

// TestPropKeyResolverKeyIsPrimary verifies that only the first key of a field
// is its primary key, in any case.
func TestPropKeyResolverKeyIsPrimary(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&spelledDefaultsConfig{})

	assert.True(t, resolver.KeyIsPrimary("delay"))
	assert.True(t, resolver.KeyIsPrimary("Delay"))
	assert.False(t, resolver.KeyIsPrimary("in"))
	assert.False(t, resolver.KeyIsPrimary("IN"))
	assert.False(t, resolver.KeyIsPrimary("unknown"))
}

// TestPropKeyResolverSetDefaultProps verifies that the defaults are set on the
// given config, or on the resolver's own config when none is given, and that
// a default that does not parse fails.
func TestPropKeyResolverSetDefaultProps(t *testing.T) {
	t.Parallel()

	config := &testStruct{Str: "changed", Signed: 3}
	resolver := NewPropKeyResolver(config)

	other := &testStruct{}
	require.NoError(t, resolver.SetDefaultProps(other))
	assert.Equal(t, testStruct{Str: "notempty", Duration: 10 * time.Second}, *other)
	assert.Equal(t, "changed", config.Str)

	require.NoError(t, resolver.SetDefaultProps(nil))
	assert.Equal(t, "notempty", config.Str)
	assert.Zero(t, config.Signed)

	bad := &testStructBadDefault{}
	badResolver := NewPropKeyResolver(bad)
	require.ErrorIs(t, badResolver.SetDefaultProps(bad), ErrParseIntFailed)
}

// TestPropKeyResolverSetDefaultPropsDeprecatedField verifies that a field with
// a deprecated tag is cleared, so its value cannot move into its replacement
// afterwards.
func TestPropKeyResolverSetDefaultPropsDeprecatedField(t *testing.T) {
	t.Parallel()

	config := &deprecatedConfig{SkipVerify: true, Insecure: true}
	resolver := NewPropKeyResolver(config)

	require.NoError(t, resolver.SetDefaultProps(nil))
	assert.False(t, config.SkipVerify)
	assert.False(t, config.Insecure)
}

// TestPropKeyResolverSetDefaultPropsZeroResolver verifies that a resolver
// that NewPropKeyResolver did not make sets the defaults of the config it is
// given, and that without a config it has no fields to set.
func TestPropKeyResolverSetDefaultPropsZeroResolver(t *testing.T) {
	t.Parallel()

	var resolver PropKeyResolver

	config := &testStruct{Str: "changed"}

	require.NoError(t, resolver.SetDefaultProps(config))
	assert.Equal(t, "notempty", config.Str)
	require.NoError(t, resolver.SetDefaultProps(nil))
}

// TestPropKeyResolverSetDefaultPropsFirstError verifies that the error of the
// first field, by field name, whose default does not parse is reported, and
// that the valid defaults are still set.
func TestPropKeyResolverSetDefaultPropsFirstError(t *testing.T) {
	t.Parallel()

	config := &testStructTwoBadDefaults{}
	resolver := NewPropKeyResolver(config)

	err := resolver.SetDefaultProps(nil)

	require.ErrorIs(t, err, ErrParseDurationFailed)
	require.NotErrorIs(t, err, ErrParseIntFailed)
	assert.Equal(t, "kept", config.Name)
}

// TestPropKeyResolverSetDefaultPropsReparseError verifies that a config prop
// default that parsed when the defaults were built, but is rejected when it is
// parsed again for a config, fails with its error and leaves the field as it
// was, while the other defaults are still set.
func TestPropKeyResolverSetDefaultPropsReparseError(t *testing.T) {
	t.Parallel()

	config := &testStructOncePropDefault{Prop: onceProp{Value: "own"}}
	resolver := NewPropKeyResolver(config)

	err := resolver.SetDefaultProps(nil)

	require.ErrorIs(t, err, errOncePropParsed)
	assert.Equal(t, "own", config.Prop.Value)
	assert.Equal(t, "kept", config.Name)
}

// TestPropKeyResolverSetDefaultPropsOtherType verifies that a config of
// another type gets its defaults by field name, even where a field of the same
// name has another type, and that a field without a default is zeroed.
func TestPropKeyResolverSetDefaultPropsOtherType(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&testStructLabelSource{})
	config := &testStructLabelTarget{Name: "own", Count: 7}

	require.NoError(t, resolver.SetDefaultProps(config))
	assert.Equal(t, label("kept"), config.Name)
	assert.Zero(t, config.Count)
}

// TestPropKeyResolverSetDefaultPropsEmptyKey verifies that a field whose key
// tag is empty has no key, so its default is not set.
func TestPropKeyResolverSetDefaultPropsEmptyKey(t *testing.T) {
	t.Parallel()

	config := &testStructEmptyKey{Unkeyed: "own"}
	resolver := NewPropKeyResolver(config)

	require.NoError(t, resolver.SetDefaultProps(nil))
	assert.Equal(t, "own", config.Unkeyed)
	assert.Equal(t, "kept", config.Name)
	assert.Equal(t, []string{"name"}, resolver.QueryFields())
}

// TestPropKeyResolverSetDefaultPropsFreshLists verifies that each config gets
// its own slice and map defaults, so changing one config's lists changes
// neither another config's nor the defaults set later.
func TestPropKeyResolverSetDefaultPropsFreshLists(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&testStructFilledListDefaults{})

	first, second := &testStructFilledListDefaults{}, &testStructFilledListDefaults{}
	require.NoError(t, resolver.SetDefaultProps(first))
	require.NoError(t, resolver.SetDefaultProps(second))

	first.Strs[0] = "changed"
	first.Pairs["x"] = "changed"

	third := &testStructFilledListDefaults{}
	require.NoError(t, resolver.SetDefaultProps(third))

	for _, config := range []*testStructFilledListDefaults{second, third} {
		assert.Equal(t, []string{"a", "b"}, config.Strs)
		assert.Equal(t, map[string]string{"x": "1"}, config.Pairs)
	}
}

// TestPropKeyResolverSetDefaultPropsEmptyLists verifies that the empty default
// of a keyed slice or map clears it, rather than leaving one empty item in a
// slice or failing for a map.
func TestPropKeyResolverSetDefaultPropsEmptyLists(t *testing.T) {
	t.Parallel()

	config := &testStructListDefaults{
		Strs:  []string{"one"},
		Props: []subPropStruct{{Value: "two"}},
		Pairs: map[string]string{"a": "1"},
	}

	resolver := NewPropKeyResolver(config)
	require.NoError(t, resolver.SetDefaultProps(nil))
	assert.Nil(t, config.Strs)
	assert.Nil(t, config.Props)
	assert.Nil(t, config.Pairs)
}

// TestPropKeyResolverSetDefaultPropsZeroValues verifies that keyed int, uint,
// enum, bool, and duration fields without a default are reset to their zero
// values, rather than failing because an empty value does not parse as them.
func TestPropKeyResolverSetDefaultPropsZeroValues(t *testing.T) {
	t.Parallel()

	config := &testStructNoDefaults{Duration: time.Second, Signed: -1, Unsigned: 1, Level: 2, Flag: true}

	resolver := NewPropKeyResolver(config)
	require.NoError(t, resolver.SetDefaultProps(nil))
	assert.Equal(t, testStructNoDefaults{}, *config)
}

// TestPropKeyResolverUpdateConfigFromParams verifies that params set the
// matching keys on the given config or the resolver's own, that the first
// invalid param in key order stops the update with an error naming it, and
// that nil params change nothing.
func TestPropKeyResolverUpdateConfigFromParams(t *testing.T) {
	t.Parallel()

	config := &testStruct{}
	resolver := NewPropKeyResolver(config)

	require.NoError(t, resolver.UpdateConfigFromParams(nil, &types.Params{"str": "newValue"}))
	assert.Equal(t, "newValue", config.Str)

	err := resolver.UpdateConfigFromParams(nil, &types.Params{"signed": "1", "b": "c", "str": "val"})
	require.ErrorIs(t, err, ErrInvalidConfigKey)
	require.ErrorContains(t, err, `setting param "b"`)
	assert.Zero(t, config.Signed, "no param after the failing one applies")
	assert.Equal(t, "newValue", config.Str)

	other := &testStruct{}
	require.NoError(t, resolver.UpdateConfigFromParams(other, &types.Params{"str": "other"}))
	assert.Equal(t, "other", other.Str)
	assert.Equal(t, "newValue", config.Str)

	require.NoError(t, resolver.UpdateConfigFromParams(nil, nil))
}

// TestPropKeyResolverConflictingParams verifies that params giving one key
// in two spellings are rejected before any is applied, while an unknown key in
// two spellings is reported as unknown.
func TestPropKeyResolverConflictingParams(t *testing.T) {
	t.Parallel()

	config := &testStruct{}
	resolver := NewPropKeyResolver(config)

	err := resolver.UpdateConfigFromParams(nil, &types.Params{"str": "a", "STR": "b", "signed": "3"})
	require.ErrorIs(t, err, ErrConflictingKeys)
	require.ErrorContains(t, err, `"STR" and "str"`)
	assert.Empty(t, config.Str)
	assert.Zero(t, config.Signed)

	err = resolver.UpdateConfigFromParams(nil, &types.Params{"foo": "1", "FOO": "1"})
	require.ErrorIs(t, err, ErrInvalidConfigKey)
	require.NotErrorIs(t, err, ErrConflictingKeys)
}

// TestPropKeyResolverPayloadKeys verifies that the payload keys passed to
// UpdateConfigFromParams are skipped only in their exact spelling, even when
// one names a config key. Any other unknown param is still an error.
func TestPropKeyResolverPayloadKeys(t *testing.T) {
	t.Parallel()

	config := &testStruct{}
	resolver := NewPropKeyResolver(config)
	require.NoError(t, resolver.SetDefaultProps(config))

	require.NoError(t, resolver.UpdateConfigFromParams(nil, &types.Params{
		"username": "bot", "str": "payload", "signed": "4",
	}, "username", "str"))
	assert.Equal(t, "notempty", config.Str, "a payload key does not set the config")
	assert.Equal(t, 4, config.Signed)

	err := resolver.UpdateConfigFromParams(nil, &types.Params{"UserName": "bot"}, "username")
	require.ErrorIs(t, err, ErrInvalidConfigKey)

	err = resolver.UpdateConfigFromParams(nil, &types.Params{"other": "x"}, "username")
	require.ErrorIs(t, err, ErrInvalidConfigKey)
}

// TestApplyParams verifies that ApplyParams applies the send params to the
// config it is given and leaves the config unchanged without params or when a
// param fails after an earlier one applied.
func TestApplyParams(t *testing.T) {
	t.Parallel()

	stored := testStruct{Str: "stored"}
	resolver := NewPropKeyResolver(&stored)

	sent := stored
	require.NoError(t, ApplyParams(&resolver, &sent, &types.Params{"str": "sent", "content": "payload"}, "content"))
	assert.Equal(t, "sent", sent.Str)
	assert.Equal(t, "stored", stored.Str)

	for _, params := range []*types.Params{nil, {}, {"signed": "3", "zzz": "x"}} {
		sent = stored
		_ = ApplyParams(&resolver, &sent, params)
		assert.Equal(t, stored, sent)
	}

	sent = stored
	require.ErrorIs(t, ApplyParams(&resolver, &sent, &types.Params{"nope": "x"}), ErrInvalidConfigKey)
}

// TestApplyKnownParams verifies that ApplyKnownParams applies only the params
// that name config keys, in any case, and ignores the rest, including the
// reserved title. One key in two spellings is still rejected. The config is
// left unchanged without params or when a param fails.
func TestApplyKnownParams(t *testing.T) {
	t.Parallel()

	stored := testStruct{Str: "stored"}
	resolver := NewPropKeyResolver(&stored)

	sent := stored
	require.NoError(t, ApplyKnownParams(&resolver, &sent, &types.Params{
		"Str": "sent", "SIGNED": "5", "content": "payload", types.TitleKey: "title",
	}))
	assert.Equal(t, "sent", sent.Str)
	assert.Equal(t, 5, sent.Signed)
	assert.Equal(t, "stored", stored.Str)

	for _, params := range []*types.Params{nil, {}} {
		sent = stored
		require.NoError(t, ApplyKnownParams(&resolver, &sent, params))
		assert.Equal(t, stored, sent)
	}

	sent = stored
	require.ErrorIs(t, ApplyKnownParams(&resolver, &sent, &types.Params{"str": "a", "STR": "b"}), ErrConflictingKeys)
	assert.Equal(t, stored, sent)

	err := ApplyKnownParams(&resolver, &sent, &types.Params{"duration": "1m", "Signed": "many", "other": "x"})
	require.ErrorIs(t, err, ErrParseIntFailed)
	require.ErrorContains(t, err, `setting param "Signed"`)
	assert.Equal(t, stored, sent)
}

// TestApplyParamsWithoutParamsDoesNotAllocate verifies that a send without
// params keeps its config off the heap, where applying params would move it.
func TestApplyParamsWithoutParamsDoesNotAllocate(t *testing.T) { //nolint:paralleltest // AllocsPerRun cannot run in a parallel test.
	stored := testStruct{Str: "stored"}
	resolver := NewPropKeyResolver(&stored)
	params := types.Params{}

	allocs := testing.AllocsPerRun(100, func() {
		sent := stored
		_ = ApplyParams(&resolver, &sent, &params)
		_ = ApplyKnownParams(&resolver, &sent, &params)
		appliedSink = sent
	})
	assert.Zero(t, allocs)
}

// TestPropKeyResolverZeroValueParams verifies that a resolver that
// NewPropKeyResolver did not make, as in a service built without Initialize,
// applies params with the keys of the config it is given. An unknown key is
// still rejected, and so is every key of a config whose fields cannot be set,
// such as nil, a nil pointer, or a struct passed by value.
func TestPropKeyResolverZeroValueParams(t *testing.T) {
	t.Parallel()

	var resolver PropKeyResolver

	config := &testStruct{}
	require.NoError(t, resolver.UpdateConfigFromParams(config, &types.Params{"str": "val", "content": "payload"}, "content"))
	assert.Equal(t, "val", config.Str)
	require.ErrorIs(t, resolver.UpdateConfigFromParams(config, &types.Params{"nope": "x"}), ErrInvalidConfigKey)

	known := &testStruct{}
	require.NoError(t, ApplyKnownParams(&resolver, known, &types.Params{"SIGNED": "5", "other": "x"}))
	assert.Equal(t, 5, known.Signed)

	// Without a config whose fields can be set, there are no keys to apply, so
	// every key is unknown and empty params change nothing. Each config is
	// given a key its type declares.
	var nilConfig *testStruct

	unsettable := []struct {
		config types.ServiceConfig
		key    string
	}{
		{config: nil, key: "str"},
		{config: nilConfig, key: "str"},
		{config: valueKeyedConfig{}, key: "name"},
	}

	for _, tc := range unsettable {
		require.ErrorIs(t, resolver.UpdateConfigFromParams(tc.config, &types.Params{tc.key: "val"}), ErrInvalidConfigKey)
		require.NoError(t, resolver.UpdateConfigFromParams(tc.config, &types.Params{}))
	}
}

// TestPropKeyResolverReservedParams verifies that the reserved params
// are skipped when the config does not declare them, and applied when it does.
// Other unknown params are still reported.
func TestPropKeyResolverReservedParams(t *testing.T) {
	t.Parallel()

	config := &testStruct{}
	resolver := NewPropKeyResolver(config)

	require.NoError(t, resolver.UpdateConfigFromParams(nil, &types.Params{
		types.TitleKey: "title", types.MessageKey: "message", "Level": "warning", types.TimestampKey: "1700000000", "str": "val",
	}))
	assert.Equal(t, "val", config.Str)

	titled := &titledConfig{}
	titledResolver := NewPropKeyResolver(titled)
	require.NoError(t, titledResolver.UpdateConfigFromParams(nil, &types.Params{types.TitleKey: "applied"}))
	assert.Equal(t, "applied", titled.Title)

	err := resolver.UpdateConfigFromParams(nil, &types.Params{types.TitleKey: "title", "titel": "typo"})
	require.ErrorIs(t, err, ErrInvalidConfigKey)
	require.ErrorContains(t, err, "titel")
}

// TestPropKeyResolverDeprecatedKeySet verifies that a deprecated key sets its
// field in any case and is reported. It is listed among the query fields but
// is never primary, so a URL never contains it.
func TestPropKeyResolverDeprecatedKeySet(t *testing.T) {
	t.Parallel()

	config := &deprecatedConfig{}
	resolver := NewPropKeyResolver(config)

	assert.Equal(t, []string{"insecure", "noverify", "pin", "skipverify", "token"}, resolver.QueryFields())
	assert.False(t, resolver.KeyIsPrimary("insecure"))
	assert.False(t, resolver.KeyIsPrimary("NoVerify"))
	assert.True(t, resolver.KeyIsPrimary("skipverify"))
	assert.Empty(t, resolver.DeprecatedKeys())

	require.NoError(t, resolver.Set("NOVERIFY", "yes"))
	require.NoError(t, resolver.Set("insecure", "yes"))
	assert.True(t, config.SkipVerify)
	assert.Equal(t, []Deprecation{
		{Name: "insecure", Replacement: "skipverify"},
		{Name: "noverify", Replacement: "skipverify"},
	}, resolver.DeprecatedKeys())
	assert.Equal(t, "skipverify=Yes", BuildQuery(&resolver))
	assert.False(t, resolver.KeepsDefault(config, nil, "skipverify"))
}

// TestPropKeyResolverDeprecatedKeyOrder verifies that a key that is not
// deprecated wins over a deprecated key for the same field in either order.
// The value of a deprecated key that loses is still checked.
func TestPropKeyResolverDeprecatedKeyOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keys []string
	}{
		{name: "deprecated key first", keys: []string{"insecure", "skipverify"}},
		{name: "replacement key first", keys: []string{"skipverify", "insecure"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &deprecatedConfig{}
			resolver := NewPropKeyResolver(config)
			values := map[string]string{"insecure": "yes", "skipverify": "no"}

			for _, key := range tt.keys {
				require.NoError(t, resolver.Set(key, values[key]))
			}

			assert.False(t, config.SkipVerify)
			assert.Equal(t, []Deprecation{{Name: "insecure", Replacement: "skipverify"}}, resolver.DeprecatedKeys())
			require.ErrorIs(t, resolver.Set("insecure", "maybe"), ErrInvalidBoolValue)
			assert.False(t, config.SkipVerify)
		})
	}
}

// TestPropKeyResolverDeprecatedParams verifies how params with deprecated
// keys are handled.
//
//   - They are reported once each, in lower case and sorted, without
//     changing the resolver.
//   - They set their field.
//   - A replacement key in the same params wins.
//   - Moving them first keeps the other keys in sorted order, so the first
//     failing key is still the first in sorted order.
func TestPropKeyResolverDeprecatedParams(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&deprecatedConfig{})

	// A resolver that NewPropKeyResolver did not make reads the keys from the
	// config's type.
	for name, reporter := range map[string]*PropKeyResolver{"made": &resolver, "zero value": {}} {
		assert.Empty(t, reporter.DeprecatedParams(&deprecatedConfig{}, nil), name)
		assert.Equal(t, []Deprecation{
			{Name: "insecure", Replacement: "skipverify"},
			{Name: "noverify", Replacement: "skipverify"},
		}, reporter.DeprecatedParams(&deprecatedConfig{}, &types.Params{"Insecure": "yes", "noverify": "yes", "skipverify": "no", "token": "x"}), name)
		assert.Equal(t, []Deprecation{{Name: "insecure", Replacement: "skipverify"}},
			reporter.DeprecatedParams(&deprecatedConfig{}, &types.Params{"Insecure": "yes", "insecure": "no"}),
			"%s: one key in two spellings is reported once", name)
	}

	var zero PropKeyResolver

	assert.Empty(t, zero.DeprecatedParams(&testStruct{}, &types.Params{"str": "x"}), "a config type without deprecated keys")

	assert.Empty(t, resolver.DeprecatedKeys(), "params should not be recorded as set")

	deprecatedOnly := &deprecatedConfig{}
	require.NoError(t, resolver.UpdateConfigFromParams(deprecatedOnly, &types.Params{"Insecure": "yes"}))
	assert.True(t, deprecatedOnly.SkipVerify)
	assert.False(t, resolver.KeepsDefault(deprecatedOnly, &types.Params{"Insecure": "yes"}, "skipverify"))

	both := &deprecatedConfig{}
	require.NoError(t, resolver.UpdateConfigFromParams(both, &types.Params{"insecure": "yes", "SkipVerify": "no"}))
	assert.False(t, both.SkipVerify)

	err := resolver.UpdateConfigFromParams(&deprecatedConfig{}, &types.Params{"aa": "1", "bb": "1", "insecure": "yes"})
	require.ErrorIs(t, err, ErrInvalidConfigKey)
	require.ErrorContains(t, err, `setting param "aa"`)
}

// TestPropKeyResolverReplacedKey verifies that a key another key replaces
// sets the replacement's field with its mapped value, in any case, and is
// reported as deprecated.
//
// Its own field keeps its default, its keys are never primary, and a config
// URL never holds them. A value without a mapping fails and changes nothing.
// A field without a mapping passes its value as written.
func TestPropKeyResolverReplacedKey(t *testing.T) {
	t.Parallel()

	config := &replacedConfig{}
	resolver := NewPropKeyResolver(config)
	require.NoError(t, resolver.SetDefaultProps(config))

	assert.Equal(t, []string{"disabletls", "label", "name", "proto", "scheme"}, resolver.QueryFields())
	assert.False(t, resolver.KeyIsPrimary("scheme"))
	assert.False(t, resolver.KeyIsPrimary("proto"))
	assert.True(t, resolver.KeyIsPrimary("disabletls"))

	require.NoError(t, resolver.Set("SCHEME", "HTTP"))
	assert.True(t, config.DisableTLS)
	assert.Equal(t, "https", config.Scheme, "the replaced field should keep its default")
	assert.Equal(t, "disabletls=Yes", BuildQuery(&resolver))

	require.NoError(t, resolver.Set("proto", "https"))
	assert.False(t, config.DisableTLS)

	require.ErrorIs(t, resolver.Set("scheme", "ftp"), ErrInvalidValueForType)
	assert.False(t, config.DisableTLS)

	require.NoError(t, resolver.Set("label", "Old Label"))
	assert.Equal(t, "Old Label", config.Name)
	assert.Empty(t, config.Label)

	assert.Equal(t, []Deprecation{
		{Name: "label", Replacement: "name"},
		{Name: "proto", Replacement: "disabletls"},
		{Name: "scheme", Replacement: "disabletls"},
	}, resolver.DeprecatedKeys())

	config.Scheme = "http"

	assert.Equal(t, "disabletls=Yes&name=Old+Label", BuildQuery(&resolver), "a config URL should hold the replacement key, never a replaced key")
}

// TestPropKeyResolverReplacedKeyOrder verifies that the replacement key wins
// over a replaced key in either order of a URL query, and that the URL records
// the replacement's field. The value of a replaced key that loses is still
// checked.
func TestPropKeyResolverReplacedKeyOrder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keys []string
	}{
		{name: "replaced key first", keys: []string{"scheme", "disabletls"}},
		{name: "replacement key first", keys: []string{"disabletls", "scheme"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &replacedConfig{}
			resolver := NewPropKeyResolver(config)
			values := map[string]string{"scheme": "http", "disabletls": "no"}

			for _, key := range tt.keys {
				require.NoError(t, resolver.Set(key, values[key]))
			}

			assert.False(t, config.DisableTLS)
		})
	}

	config := &replacedConfig{}
	resolver := NewPropKeyResolver(config)
	require.NoError(t, ApplyQuery(&resolver, url.Values{"scheme": {"https"}}))
	assert.False(t, config.DisableTLS)
	assert.False(t, resolver.KeepsDefault(config, nil, "disabletls"), "the URL should record the replacement's field")

	require.NoError(t, resolver.Set("disabletls", "no"))
	require.ErrorIs(t, resolver.Set("scheme", "ftp"), ErrInvalidValueForType, "a losing replaced key should still be checked")
}

// TestPropKeyResolverReplacedParams verifies that params with a replaced key
// are reported, set the replacement's field over the config's value, and lose
// to the replacement key in the same params.
func TestPropKeyResolverReplacedParams(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&replacedConfig{})
	params := &types.Params{"Scheme": "https"}

	assert.Equal(t, []Deprecation{{Name: "scheme", Replacement: "disabletls"}}, resolver.DeprecatedParams(&replacedConfig{}, params))

	enabled := &replacedConfig{DisableTLS: true}
	require.NoError(t, resolver.UpdateConfigFromParams(enabled, params))
	assert.False(t, enabled.DisableTLS)
	assert.False(t, resolver.KeepsDefault(enabled, &types.Params{"scheme": "http"}, "disabletls"))

	both := &replacedConfig{}
	require.NoError(t, resolver.UpdateConfigFromParams(both, &types.Params{"scheme": "http", "DisableTLS": "no"}))
	assert.False(t, both.DisableTLS)

	err := resolver.UpdateConfigFromParams(&replacedConfig{}, &types.Params{"scheme": "ftp"})
	require.ErrorIs(t, err, ErrInvalidValueForType)
	require.ErrorContains(t, err, `setting param "scheme"`)
}

// TestPropKeyResolverReplacedDeprecatedKey verifies that a deprecated key of a
// replaced field sets the replacement's field and is reported as deprecated in
// favor of the replacement key, which wins when both are set.
func TestPropKeyResolverReplacedDeprecatedKey(t *testing.T) {
	t.Parallel()

	config := &passThroughReplacedConfig{}
	resolver := NewPropKeyResolver(config)

	assert.Equal(t, []string{"count", "old", "older"}, resolver.QueryFields())

	require.NoError(t, resolver.Set("older", "7"))
	assert.Equal(t, 7, config.Count)
	assert.Empty(t, config.Old)
	assert.Equal(t, []Deprecation{{Name: "older", Replacement: "count"}}, resolver.DeprecatedKeys())

	require.NoError(t, resolver.Set("count", "3"))
	require.NoError(t, resolver.Set("older", "9"))
	assert.Equal(t, 3, config.Count, "the replacement key should win")
}

// TestPropKeyResolverReplacementResetsReplaced verifies that setting a
// replacement's field, through its own key or a replaced key, resets the
// replaced field to its default. A value set on it in code before then no
// longer overrides the replacement when the config is synced.
func TestPropKeyResolverReplacementResetsReplaced(t *testing.T) {
	t.Parallel()

	// tests lists queries that set DisableTLS on a config whose Scheme was set
	// to http in code, with the DisableTLS each should leave after a sync.
	tests := []struct {
		query url.Values
		name  string
		want  bool
	}{
		{name: "replacement key", query: url.Values{"disabletls": {"no"}}, want: false},
		{name: "replaced key", query: url.Values{"scheme": {"https"}}, want: false},
		{name: "both keys", query: url.Values{"disabletls": {"no"}, "scheme": {"http"}}, want: false},
		{name: "replaced key turning TLS off", query: url.Values{"scheme": {"http"}}, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			config := &replacedConfig{Scheme: "http", Label: "code"}
			resolver := NewPropKeyResolver(config)
			require.NoError(t, ApplyQuery(&resolver, tt.query))
			assert.Equal(t, "https", config.Scheme)
			assert.Equal(t, "code", config.Label, "a field another key does not replace should keep its value")

			_, err := SyncDeprecatedFields(config)
			require.NoError(t, err)
			assert.Equal(t, tt.want, config.DisableTLS)
		})
	}

	labeled := &replacedConfig{Label: "code"}
	resolver := NewPropKeyResolver(labeled)
	require.NoError(t, resolver.UpdateConfigFromParams(labeled, &types.Params{"name": "param"}))
	assert.Empty(t, labeled.Label, "a replaced field without a default should be cleared")
	assert.Equal(t, "param", labeled.Name)
}

// TestPropKeyResolverReplacedKeyMissing verifies that a replaced key is left
// out when its tags fail [SyncDeprecatedFields], so it fails as an unknown key.
// The cases cover these tags:
//   - a replacement key that no field has as its primary key
//   - an empty replacement key
//   - a replacement key whose field's keys are replaced too
//   - a replaced field that is not a string
//   - a mapped value that the replacement cannot hold
//   - a malformed value mapping
func TestPropKeyResolverReplacedKeyMissing(t *testing.T) {
	t.Parallel()

	// tests lists configs with a replaced key named old that has no usable
	// replacement, with the keys the resolver keeps.
	tests := []struct {
		config types.ServiceConfig
		name   string
		keys   []string
	}{
		{name: "missing replacement", config: &unknownReplacementKeyConfig{}, keys: []string{}},
		{name: "empty replacement key", config: &emptyReplacedByConfig{}, keys: []string{"new"}},
		{name: "chained replacement", config: &chainedReplacedConfig{}, keys: []string{"newest"}},
		{name: "replaced field that is not a string", config: &nonStringReplacedConfig{}, keys: []string{"new"}},
		{name: "mapped value the replacement cannot hold", config: &unparsableReplacedValueConfig{}, keys: []string{"new"}},
		{name: "malformed value mapping", config: &malformedReplacedValuesConfig{}, keys: []string{"new"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			resolver := NewPropKeyResolver(tt.config)

			require.ErrorIs(t, resolver.Set("old", "x"), ErrInvalidConfigKey)
			assert.Equal(t, tt.keys, resolver.QueryFields())
		})
	}
}

// TestPropKeyResolverKeepsDefaultConcurrent verifies that concurrent sends can
// check defaults with one resolver whose defaults are not yet built.
//
// Run it with -race.
func TestPropKeyResolverKeepsDefaultConcurrent(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&spelledDefaultsConfig{})
	params := &types.Params{types.TitleKey: "Backup"}

	const sends = 8

	var wg sync.WaitGroup

	kept := make([]bool, sends)

	for i := range sends {
		wg.Go(func() {
			// Broken's default does not parse, so SetDefaultProps reports an
			// error after it has set every other default.
			config := &spelledDefaultsConfig{}
			_ = resolver.SetDefaultProps(config)

			kept[i] = resolver.KeepsDefault(config, params, "level")
		})
	}

	wg.Wait()

	for i := range sends {
		assert.True(t, kept[i], "send %d", i)
	}
}

// TestPropKeyResolverDeprecatedParamsConcurrent verifies that concurrent sends
// can check and apply deprecated params with one resolver. Run it with -race.
func TestPropKeyResolverDeprecatedParamsConcurrent(t *testing.T) {
	t.Parallel()

	resolver := NewPropKeyResolver(&deprecatedConfig{})
	params := &types.Params{"insecure": "yes", "token": "x"}

	const sends = 8

	var wg sync.WaitGroup

	configs := make([]*deprecatedConfig, sends)
	reported := make([][]Deprecation, sends)
	errs := make([]error, sends)

	for i := range sends {
		wg.Go(func() {
			configs[i] = &deprecatedConfig{}
			reported[i] = resolver.DeprecatedParams(configs[i], params)
			errs[i] = resolver.UpdateConfigFromParams(configs[i], params)
		})
	}

	wg.Wait()

	for i := range sends {
		require.NoError(t, errs[i])
		assert.Len(t, reported[i], 1)
		assert.True(t, configs[i].SkipVerify)
	}
}

// GetURL returns an empty URL. The resolver tests do not use it.
//
// Returns:
//   - *url.URL: an empty URL.
func (c *titledConfig) GetURL() *url.URL { return &url.URL{} }

// SetURL ignores the URL. The resolver tests do not use it.
//
// Parameters:
//   - *url.URL: unused.
//
// Returns:
//   - error: always nil.
func (c *titledConfig) SetURL(*url.URL) error { return nil }

// Enums returns no enum formatters.
//
// Returns:
//   - map[string]types.EnumFormatter: always nil.
func (valueKeyedConfig) Enums() map[string]types.EnumFormatter { return nil }

// GetURL returns an empty URL. The resolver tests do not use it.
//
// Returns:
//   - *url.URL: an empty URL.
func (valueKeyedConfig) GetURL() *url.URL { return &url.URL{} }

// SetURL ignores the URL. The resolver tests do not use it.
//
// Parameters:
//   - *url.URL: unused.
//
// Returns:
//   - error: always nil.
func (valueKeyedConfig) SetURL(*url.URL) error { return nil }

// Enums returns the enum formatter of the Level field.
//
// Returns:
//   - map[string]types.EnumFormatter: the enum formatters by field name.
func (c *spelledDefaultsConfig) Enums() map[string]types.EnumFormatter {
	return map[string]types.EnumFormatter{"Level": spelledLevels}
}

// GetURL returns an empty URL. The resolver tests do not use it.
//
// Returns:
//   - *url.URL: an empty URL.
func (c *spelledDefaultsConfig) GetURL() *url.URL { return &url.URL{} }

// SetURL ignores the URL. The resolver tests do not use it.
//
// Parameters:
//   - *url.URL: unused.
//
// Returns:
//   - error: always nil.
func (c *spelledDefaultsConfig) SetURL(*url.URL) error { return nil }

// Get reads no keys.
//
// Parameters:
//   - string: unused.
//
// Returns:
//   - string: always "".
//   - error: always [ErrInvalidConfigKey].
func (c *resolvingConfig) Get(string) (string, error) { return "", ErrInvalidConfigKey }

// GetURL returns an empty URL. The resolver tests do not use it.
//
// Returns:
//   - *url.URL: an empty URL.
func (c *resolvingConfig) GetURL() *url.URL { return &url.URL{} }

// QueryFields lists no keys.
//
// Returns:
//   - []string: always nil.
func (c *resolvingConfig) QueryFields() []string { return nil }

// Set writes no keys.
//
// Parameters:
//   - string: unused.
//   - string: unused.
//
// Returns:
//   - error: always [ErrInvalidConfigKey].
func (c *resolvingConfig) Set(string, string) error { return ErrInvalidConfigKey }

// SetURL ignores the URL. The resolver tests do not use it.
//
// Parameters:
//   - *url.URL: unused.
//
// Returns:
//   - error: always nil.
func (c *resolvingConfig) SetURL(*url.URL) error { return nil }
