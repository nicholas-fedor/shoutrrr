package lists

import (
	"testing"
)

// BenchmarkNonEmpty measures dropping the empty elements of a list setting, as
// each send of a service with one does.
//
// Most lists hold no empty element, so that case must not allocate.
func BenchmarkNonEmpty(b *testing.B) {
	// cases holds three chats without an empty element, and the same chats
	// with the one a trailing comma leaves.
	cases := []struct {
		name   string
		values []string
	}{
		{name: "none empty", values: []string{"@alerts", "123456789", "@ops"}},
		{name: "trailing empty", values: []string{"@alerts", "123456789", "@ops", ""}},
	}

	for _, list := range cases {
		b.Run(list.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				_ = NonEmpty(list.values)
			}
		})
	}
}
