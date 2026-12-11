package laraveltelegram_test

import (
	"encoding/json"
	"testing"

	"github.com/bowerbird-si/laravel-go-telegram/laraveltelegram"
)

// FuzzChatRouteJSON ensures arbitrary JSON never panics ChatRoute.UnmarshalJSON
// and valid routes round-trip losslessly.
func FuzzChatRouteJSON(f *testing.F) {
	f.Add([]byte(`{"kind":"id","chat_id":12345}`))
	f.Add([]byte(`{"kind":"id","chat_id":"@ops_channel"}`))
	f.Add([]byte(`{"kind":"from_message"}`))
	f.Add([]byte(`null`))
	f.Add([]byte(`{}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		var route laraveltelegram.ChatRoute
		if err := json.Unmarshal(data, &route); err != nil {
			return
		}
		encoded, err := json.Marshal(route)
		if err != nil {
			t.Fatalf("Marshal failed after Unmarshal: %v", err)
		}
		var roundTripped laraveltelegram.ChatRoute
		if err := json.Unmarshal(encoded, &roundTripped); err != nil {
			t.Fatalf("second Unmarshal failed: %v", err)
		}
		if route != roundTripped {
			t.Fatalf("round-trip mismatch: %v != %v", route, roundTripped)
		}
	})
}
