package discord

import (
	"context"
	"io"
	"log"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nicholas-fedor/shoutrrr/pkg/types"
)

// acceptingClient answers every request with 204 No Content without reading
// its body, so a send benchmark measures the service's own work.
type acceptingClient struct{}

// Do answers the request with 204 No Content.
//
// Parameters:
//   - req: the request, which is not read.
//
// Returns:
//   - *http.Response: a 204 No Content response with an empty body.
//   - error: always nil.
func (acceptingClient) Do(*http.Request) (*http.Response, error) {
	return &http.Response{StatusCode: http.StatusNoContent, Body: http.NoBody}, nil
}

// BenchmarkPlainItems measures splitting a plain message into items without
// split lines. The messages repeat a six-letter word and a space. They range
// from one that fits a single chunk to one of about ten requests.
func BenchmarkPlainItems(b *testing.B) {
	// benchmarks lists the messages by name.
	benchmarks := []struct {
		name    string
		message string
	}{
		{name: "one chunk", message: strings.Repeat("abcdef ", 100)},
		{name: "one request", message: strings.Repeat("abcdef ", TotalChunkSize/7)},
		{name: "ten requests", message: strings.Repeat("abcdef ", 10*TotalChunkSize/7)},
	}

	for _, bm := range benchmarks {
		b.Run(bm.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				plainItems(bm.message, false)
			}
		})
	}
}

// BenchmarkSendItems measures a rich send through a client that accepts every
// request, from batching the items to encoding each request. Each item has a
// text, a level, a timestamp, two fields, and an author, as a container update
// notification does. Three items take one request, and thirty take three.
func BenchmarkSendItems(b *testing.B) {
	// sends lists the item counts by name.
	sends := []struct {
		name  string
		count int
	}{
		{name: "one request", count: 3},
		{name: "three requests", count: 30},
	}

	for _, send := range sends {
		items := make([]types.MessageItem, send.count)
		for i := range items {
			items[i] = types.MessageItem{
				Text:      strings.Repeat("container updated ", 20),
				Level:     types.Info,
				Timestamp: time.Unix(1700000000, 0),
				Fields: []types.Field{
					{Key: "Image", Value: "nginx:latest"},
					{Key: "Host", Value: "host-01"},
					{Key: "embed_author_name", Value: "Watchtower"},
				},
				File: nil,
			}
		}

		service := newTestService(b, acceptingClient{})
		service.SetLogger(log.New(io.Discard, "", 0))

		b.Run(send.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if err := service.SendItemsContext(context.Background(), items, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkSendLines measures a plain send that sends each of its 200 lines
// as an embed, through a client that accepts every request.
func BenchmarkSendLines(b *testing.B) {
	message := strings.Repeat("lorem ipsum dolor sit amet\n", 200)
	service := newTestService(b, acceptingClient{})
	service.SetLogger(log.New(io.Discard, "", 0))
	service.Config.SplitLines = true

	params := types.Params{"title": "Updates"}

	b.ReportAllocs()

	for b.Loop() {
		if err := service.SendContext(context.Background(), message, &params); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkSendPlain measures a short plain send through a client that accepts
// every request. Three sends go as content, with no params, a level param, or
// mentions. A send with a title goes as an embed with its level footer. The
// config holds its defaults, as Initialize sets them, so the level param maps.
func BenchmarkSendPlain(b *testing.B) {
	message := strings.Repeat("Watchtower updated nginx, redis, and postgres. ", 12)

	// sends lists the mentions, params, and resolved level of each send by
	// name.
	sends := []struct {
		name     string
		mentions []string
		params   types.Params
		level    types.MessageLevel
	}{
		{name: "content", level: types.Unknown},
		{name: "content with level", params: types.Params{"level": "info"}, level: types.Info},
		{name: "content with mentions", mentions: []string{"here"}, level: types.Unknown},
		{name: "embed with level", params: types.Params{"level": "info", "title": "Updates"}, level: types.Info},
	}

	for _, send := range sends {
		service := newTestService(b, acceptingClient{})
		service.SetLogger(log.New(io.Discard, "", 0))

		if err := service.pkr.SetDefaultProps(service.Config); err != nil {
			b.Fatal(err)
		}

		service.Config.Mentions = send.mentions

		if level := service.plainLevel(&send.params); level != send.level {
			b.Fatalf("%s: level %v, want %v", send.name, level, send.level)
		}

		b.Run(send.name, func(b *testing.B) {
			b.ReportAllocs()

			for b.Loop() {
				if err := service.SendContext(context.Background(), message, &send.params); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
