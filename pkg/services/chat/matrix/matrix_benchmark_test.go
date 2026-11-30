package matrix

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

// acceptingHomeserver accepts the requests of a send without a network round
// trip.
type acceptingHomeserver struct{}

// Do answers req with HTTP 200. A join gets the room's ID back, and the joined
// rooms lookup gets three rooms. Any other request gets an event ID.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the reply.
//   - error: always nil.
func (acceptingHomeserver) Do(req *http.Request) (*http.Response, error) {
	reply := `{"event_id":"$143273582443PhrSn:example.com"}`

	switch {
	case req.URL.Path == apiJoinedRooms:
		reply = `{"joined_rooms":["!a:example.com","!b:example.com","!c:example.com"]}`
	case strings.HasPrefix(req.URL.Path, apiRoomJoin):
		room, _ := url.PathUnescape(strings.TrimPrefix(req.URL.EscapedPath(), apiRoomJoin))
		reply = `{"room_id":"` + room + `"}`
	default:
	}

	return &http.Response{
		StatusCode: http.StatusOK,
		Status:     "200 OK",
		Body:       io.NopCloser(strings.NewReader(reply)),
		Request:    req,
	}, nil
}

// BenchmarkSend measures sends to one listed room and to three listed rooms. It
// also measures a send to the three rooms the account has joined. The
// homeserver accepts every request, and the logger discards records.
func BenchmarkSend(b *testing.B) {
	// sends lists the rooms query of each case.
	sends := []struct {
		name  string
		query string
	}{
		{name: "one room", query: "?rooms=!a:example.com"},
		{name: "three rooms", query: "?rooms=!a:example.com,!b:example.com,!c:example.com"},
		{name: "joined rooms", query: ""},
	}

	for _, tt := range sends {
		b.Run(tt.name, func(b *testing.B) {
			serviceURL, err := url.Parse("matrix://:token@matrix.example.com/" + tt.query)
			if err != nil {
				b.Fatal(err)
			}

			service := &Service{}
			service.SetHTTPClient(acceptingHomeserver{})

			if err := service.Initialize(serviceURL, nil); err != nil {
				b.Fatal(err)
			}

			b.ReportAllocs()

			for b.Loop() {
				if err := service.Send("Message", nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
