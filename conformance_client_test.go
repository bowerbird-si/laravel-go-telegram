package telegram_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bowerbird-si/laravel-go-telegram"
)

const syntheticToken = "123456:SYNTHETIC-TEST-TOKEN"

type capturedReq struct {
	Method      string
	Path        string
	ContentType string
	Body        string
	Form        map[string]string
}

func startMockTelegramServer(t *testing.T, handler func(int, capturedReq, http.ResponseWriter)) (*httptest.Server, *[]capturedReq, *sync.Mutex) {
	t.Helper()
	var mu sync.Mutex
	var captured []capturedReq
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		bodyBytes, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, "read body failed", http.StatusInternalServerError)
			return
		}
		ct := r.Header.Get("Content-Type")
		formMap := map[string]string{}
		if strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
			vals, err := url.ParseQuery(string(bodyBytes))
			if err == nil {
				for k, v := range vals {
					if len(v) > 0 {
						formMap[k] = v[0]
					}
				}
			}
		}
		req := capturedReq{
			Method:      r.Method,
			Path:        r.URL.Path,
			ContentType: ct,
			Body:        string(bodyBytes),
			Form:        formMap,
		}
		mu.Lock()
		idx := len(captured)
		captured = append(captured, req)
		mu.Unlock()
		handler(idx, req, w)
	}))
	t.Cleanup(srv.Close)
	return srv, &captured, &mu
}

func assertFormMatchesFixture(t *testing.T, caseID string, got capturedReq, wantReq map[string]any, baseURI string) {
	t.Helper()
	if got.Method != wantReq["method"].(string) {
		t.Fatalf("%s: method = %q, want %q", caseID, got.Method, wantReq["method"])
	}
	wantURI := wantReq["uri"].(string)
	wantPath := strings.TrimPrefix(wantURI, "https://api.telegram.org")
	if got.Path != wantPath {
		t.Fatalf("%s: path = %q, want %q (baseURI=%s)", caseID, got.Path, wantPath, baseURI)
	}
	wantCT := wantReq["content_type_kind"].(string)
	if !strings.HasPrefix(got.ContentType, wantCT) {
		t.Fatalf("%s: Content-Type = %q, want prefix %q", caseID, got.ContentType, wantCT)
	}
	wantForm := wantReq["form"].(map[string]any)
	if len(got.Form) != len(wantForm) {
		t.Fatalf("%s: form key count mismatch\ngot:  %#v\nwant: %#v", caseID, got.Form, wantForm)
	}
	for k, wv := range wantForm {
		ws := wv.(string)
		gs, ok := got.Form[k]
		if !ok {
			t.Fatalf("%s: missing form field %q in %#v", caseID, k, got.Form)
		}
		if embeddedJSONFields[k] {
			if !reflect.DeepEqual(decodeJSONValue(t, []byte(gs)), decodeJSONValue(t, []byte(ws))) {
				t.Fatalf("%s: form JSON field %q mismatch\ngot:  %s\nwant: %s", caseID, k, gs, ws)
			}
			continue
		}
		if gs != ws {
			t.Fatalf("%s: form field %q = %q, want %q", caseID, k, gs, ws)
		}
	}
}

func TestConformanceChunkedDeliveryWire(t *testing.T) {
	cases := loadCasesByID(t, "message.json")
	chunkIDs := []string{
		"message:chunk:short-no-split",
		"message:chunk:multibyte-utf8",
		"message:chunk:newline-over-space",
		"message:chunk:space-over-hard-split",
		"message:chunk:delimiter-on-boundary",
		"message:chunk:delimiter-free-tail",
		"message:chunk:single-char",
		"message:chunk:reply-markup-last-only",
		"message:chunk:clamp-over-4096",
	}

	for _, id := range chunkIDs {
		t.Run(id, func(t *testing.T) {
			c := cases[id]
			srv, captured, mu := startMockTelegramServer(t, func(i int, _ capturedReq, w http.ResponseWriter) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":1}}`)
			})
			var sleeps []int64
			client, err := telegram.NewClient(
				syntheticToken,
				telegram.WithBaseURI(srv.URL),
				telegram.WithSleeper(func(_ context.Context, d time.Duration) error {
					sleeps = append(sleeps, int64(d/time.Second))
					return nil
				}),
			)
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}

			msg := telegram.NewMessage(c["text"].(string)).
				To(12345).
				Chunk(int(c["limit"].(int64)))
			if c["with_button"].(bool) {
				msg = msg.Button("Laravel", "https://laravel.com")
			}

			res, err := client.Send(context.Background(), msg.Envelope())
			if err != nil {
				t.Fatalf("Send: %v", err)
			}
			wantPayloads := c["payloads"].([]any)
			if !res.Chunked || len(res.Responses) != len(wantPayloads) {
				t.Fatalf("unexpected chunked result: chunked=%v len=%d want=%d", res.Chunked, len(res.Responses), len(wantPayloads))
			}

			mu.Lock()
			gotReqs := append([]capturedReq(nil), (*captured)...)
			mu.Unlock()
			if len(gotReqs) != len(wantPayloads) {
				t.Fatalf("requests = %d, want %d", len(gotReqs), len(wantPayloads))
			}
			for i, wp := range wantPayloads {
				wm := wp.(map[string]any)
				if len(gotReqs[i].Form) != len(wm) {
					t.Fatalf("chunk[%d] form key count mismatch: got %#v want %#v", i, gotReqs[i].Form, wm)
				}
				for k, wv := range wm {
					ws := wv.(string)
					gs := gotReqs[i].Form[k]
					if embeddedJSONFields[k] {
						if !reflect.DeepEqual(decodeJSONValue(t, []byte(gs)), decodeJSONValue(t, []byte(ws))) {
							t.Fatalf("chunk[%d] %q JSON mismatch: got %s want %s", i, k, gs, ws)
						}
						continue
					}
					if gs != ws {
						t.Fatalf("chunk[%d] %q = %q, want %q", i, k, gs, ws)
					}
				}
			}

			wantSleepsAny := c["sleeps"].([]any)
			wantSleeps := make([]int64, len(wantSleepsAny))
			for i, s := range wantSleepsAny {
				wantSleeps[i] = s.(int64)
			}
			if len(sleeps) == 0 && len(wantSleeps) == 0 {
				return
			}
			if !reflect.DeepEqual(sleeps, wantSleeps) {
				t.Fatalf("sleeps = %v, want %v", sleeps, wantSleeps)
			}
		})
	}
}

func TestConformanceRichMessageDraftSendAndFinalizeWire(t *testing.T) {
	cases := loadCasesByID(t, "rich_message.json")
	c := cases["rich-message-draft:send-and-finalize-wire"]

	srv, captured, mu := startMockTelegramServer(t, func(i int, _ capturedReq, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		if i == 0 {
			_, _ = io.WriteString(w, `{"ok":true,"result":true}`)
		} else {
			_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":99}}`)
		}
	})

	client, err := telegram.NewClient(syntheticToken, telegram.WithBaseURI(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	draft := telegram.NewRichMessageDraft("Streaming").
		To(12345).
		DraftID(42).
		CanStop().
		KeepOnStop()

	if _, err := client.Send(context.Background(), draft.Envelope()); err != nil {
		t.Fatalf("Send draft: %v", err)
	}
	if _, err := client.FinalizeDraft(context.Background(), draft); err != nil {
		t.Fatalf("FinalizeDraft: %v", err)
	}

	mu.Lock()
	got := append([]capturedReq(nil), (*captured)...)
	mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("got %d requests, want 2", len(got))
	}

	assertFormMatchesFixture(t, "draft send", got[0], c["send_request"].(map[string]any), srv.URL)
	assertFormMatchesFixture(t, "draft finalize", got[1], c["finalize_request"].(map[string]any), srv.URL)
	assertPayloadMatchesFixture(t, "draft unchanged after finalize", draft.ToPayload(), c["draft_payload_unchanged"])
}

func TestConformanceClientEndpointsErrorsAndRetries(t *testing.T) {
	cases := loadCasesByID(t, "client.json")

	// client:config:base-uri
	cfgCase := cases["client:config:base-uri"]
	defaultClient, err := telegram.NewClient(syntheticToken)
	if err != nil {
		t.Fatalf("NewClient default: %v", err)
	}
	if defaultClient.BaseURI() != cfgCase["default_base_uri"].(string) {
		t.Fatalf("default base_uri = %q", defaultClient.BaseURI())
	}
	trimmedClient, err := telegram.NewClient(syntheticToken, telegram.WithBaseURI("https://example.com///"))
	if err != nil {
		t.Fatalf("NewClient trimmed: %v", err)
	}
	if trimmedClient.BaseURI() != cfgCase["trimmed_base_uri"].(string) {
		t.Fatalf("trimmed base_uri = %q", trimmedClient.BaseURI())
	}
	if int64(telegram.DefaultTimeout/time.Second) != cfgCase["default_timeout"].(int64) {
		t.Fatalf("DefaultTimeout = %v", telegram.DefaultTimeout)
	}
	if int64(telegram.DefaultConnectTimeout/time.Second) != cfgCase["default_connect_timeout"].(int64) {
		t.Fatalf("DefaultConnectTimeout = %v", telegram.DefaultConnectTimeout)
	}

	// client:endpoints:all (all 21 calls across all 19 Bot API methods)
	srv, captured, mu := startMockTelegramServer(t, func(_ int, _ capturedReq, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{}}`)
	})
	client, err := telegram.NewClient(syntheticToken, telegram.WithBaseURI(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	ctx := context.Background()

	mustCall := func(name string, fn func() (map[string]any, error)) {
		t.Helper()
		if _, err := fn(); err != nil {
			t.Fatalf("%s failed: %v", name, err)
		}
	}

	mustCall("sendMessage", func() (map[string]any, error) {
		return client.SendMessage(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "text", Value: "Hello"},
			telegram.Entry{Key: "reply_parameters", Value: map[string]any{"message_id": 99}},
		))
	})
	mustCall("sendFile(photo)", func() (map[string]any, error) {
		return client.SendFile(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "photo", Value: "https://example.com/p.jpg"},
		), telegram.FileTypePhoto)
	})
	mustCall("sendFile(video_note)", func() (map[string]any, error) {
		return client.SendFileByType(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "video_note", Value: "https://example.com/v.mp4"},
		), "video_note")
	})
	mustCall("sendFile(live_photo)", func() (map[string]any, error) {
		return client.SendFileByType(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "live_photo", Value: "https://example.com/l.jpg"},
		), "live_photo")
	})
	mustCall("sendRichMessage", func() (map[string]any, error) {
		return client.SendRichMessage(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "rich_message", Value: "{}"},
		))
	})
	mustCall("sendRichMessageDraft", func() (map[string]any, error) {
		return client.SendRichMessageDraft(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "draft_id", Value: 1},
			telegram.Entry{Key: "rich_message", Value: "{}"},
		))
	})
	mustCall("sendPoll", func() (map[string]any, error) {
		return client.SendPoll(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "question", Value: "Q?"},
		))
	})
	mustCall("sendContact", func() (map[string]any, error) {
		return client.SendContact(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "phone_number", Value: "+10000000000"},
		))
	})
	mustCall("getUpdates", func() (map[string]any, error) {
		return client.GetUpdates(ctx, telegram.NewPayload(
			telegram.Entry{Key: "limit", Value: 5},
			telegram.Entry{Key: "offset", Value: -1},
		))
	})
	mustCall("sendLocation", func() (map[string]any, error) {
		return client.SendLocation(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "latitude", Value: 1.5},
			telegram.Entry{Key: "longitude", Value: 2.5},
		))
	})
	mustCall("sendVenue", func() (map[string]any, error) {
		return client.SendVenue(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "title", Value: "T"},
			telegram.Entry{Key: "address", Value: "A"},
		))
	})
	mustCall("sendDice", func() (map[string]any, error) {
		return client.SendDice(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "emoji", Value: "🎯"},
		))
	})
	mustCall("sendMediaGroup", func() (map[string]any, error) {
		return client.SendMediaGroup(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "media", Value: "[]"},
		))
	})
	mustCall("sendChatAction", func() (map[string]any, error) {
		return client.SendChatAction(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "action", Value: "typing"},
		))
	})
	mustCall("editMessageText", func() (map[string]any, error) {
		return client.EditMessageText(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "message_id", Value: 1},
			telegram.Entry{Key: "text", Value: "Updated"},
		))
	})
	mustCall("editMessageCaption", func() (map[string]any, error) {
		return client.EditMessageCaption(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "message_id", Value: 1},
			telegram.Entry{Key: "caption", Value: "Cap"},
		))
	})
	mustCall("editMessageMedia", func() (map[string]any, error) {
		return client.EditMessageMedia(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "message_id", Value: 1},
			telegram.Entry{Key: "media", Value: map[string]any{"type": "photo", "media": "id"}},
		))
	})
	mustCall("editMessageReplyMarkup", func() (map[string]any, error) {
		return client.EditMessageReplyMarkup(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "message_id", Value: 1},
			telegram.Entry{Key: "reply_markup", Value: "{}"},
		))
	})
	mustCall("stopPoll", func() (map[string]any, error) {
		return client.StopPoll(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "message_id", Value: 1},
		))
	})
	mustCall("deleteMessage", func() (map[string]any, error) {
		return client.DeleteMessage(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "message_id", Value: 1},
		))
	})
	mustCall("deleteMessages", func() (map[string]any, error) {
		return client.DeleteMessages(ctx, telegram.NewPayload(
			telegram.Entry{Key: "chat_id", Value: 12345},
			telegram.Entry{Key: "message_ids", Value: []int{1, 2}},
		))
	})

	wantCalls := cases["client:endpoints:all"]["calls"].([]any)
	mu.Lock()
	gotCalls := append([]capturedReq(nil), (*captured)...)
	mu.Unlock()
	if len(gotCalls) != len(wantCalls) {
		t.Fatalf("endpoint calls = %d, want %d", len(gotCalls), len(wantCalls))
	}
	for i, item := range wantCalls {
		cm := item.(map[string]any)
		assertFormMatchesFixture(t, cm["method"].(string), gotCalls[i], cm["request"].(map[string]any), srv.URL)
	}

	// client:error:missing-token
	noTokClient, err := telegram.NewClient("", telegram.WithBaseURI(srv.URL))
	if err != nil {
		t.Fatalf("NewClient empty token: %v", err)
	}
	_, err = noTokClient.SendMessage(ctx, telegram.NewPayload(telegram.Entry{Key: "chat_id", Value: 12345}))
	wantMissing := cases["client:error:missing-token"]["outcome"].(map[string]any)["message"].(string)
	if !errors.Is(err, telegram.ErrMissingToken) || err.Error() != wantMissing {
		t.Fatalf("missing token err = %v, want %q", err, wantMissing)
	}

	// 4xx/5xx error cases
	for _, cid := range []string{
		"client:error:400-description",
		"client:error:400-no-description",
		"client:error:400-invalid-json",
		"client:error:502-server",
	} {
		ec := cases[cid]
		status := int(ec["status"].(int64))
		body := ec["body"].(string)
		wantMsg := ec["outcome"].(map[string]any)["message"].(string)

		esrv, _, _ := startMockTelegramServer(t, func(_ int, _ capturedReq, w http.ResponseWriter) {
			w.WriteHeader(status)
			_, _ = io.WriteString(w, body)
		})
		ecClient, err := telegram.NewClient(syntheticToken, telegram.WithBaseURI(esrv.URL))
		if err != nil {
			t.Fatalf("%s NewClient: %v", cid, err)
		}
		_, err = ecClient.SendMessage(ctx, telegram.NewPayload(telegram.Entry{Key: "chat_id", Value: 12345}))
		if !errors.Is(err, telegram.ErrAPI) || err.Error() != wantMsg {
			t.Fatalf("%s err = %v, want %q", cid, err, wantMsg)
		}
	}

	// 429 retry cases
	type retrySpec struct {
		id        string
		responses []struct {
			status int
			body   string
		}
		expectErr  bool
		expectResp bool
	}
	retrySpecs := []retrySpec{
		{
			id: "client:retry:429-recovers",
			responses: []struct {
				status int
				body   string
			}{
				{429, `{"ok":false,"description":"Too Many Requests","parameters":{"retry_after":0}}`},
				{200, `{"ok":true,"result":{"message_id":7}}`},
			},
			expectResp: true,
		},
		{
			id: "client:retry:429-default-delay",
			responses: []struct {
				status int
				body   string
			}{
				{429, `{"ok":false}`},
				{200, `{"ok":true}`},
			},
		},
		{
			id: "client:retry:429-malformed-delay",
			responses: []struct {
				status int
				body   string
			}{
				{429, `{"ok":false,"parameters":{"retry_after":"soon"}}`},
				{200, `{"ok":true}`},
			},
		},
		{
			id: "client:retry:429-exhausted",
			responses: []struct {
				status int
				body   string
			}{
				{429, `{"ok":false,"description":"Too Many Requests: retry after 0","parameters":{"retry_after":0}}`},
				{429, `{"ok":false,"description":"Too Many Requests: retry after 0","parameters":{"retry_after":0}}`},
			},
			expectErr: true,
		},
		{
			id: "client:retry:429-above-cap",
			responses: []struct {
				status int
				body   string
			}{
				{429, `{"ok":false,"description":"Too Many Requests: retry after 3600","parameters":{"retry_after":3600}}`},
			},
			expectErr: true,
		},
	}

	for _, spec := range retrySpecs {
		t.Run(spec.id, func(t *testing.T) {
			rc := cases[spec.id]
			rsrv, rcap, rmu := startMockTelegramServer(t, func(i int, _ capturedReq, w http.ResponseWriter) {
				r := spec.responses[min(i, len(spec.responses)-1)]
				w.WriteHeader(r.status)
				_, _ = io.WriteString(w, r.body)
			})
			var sleeps []int64
			rclient, err := telegram.NewClient(
				syntheticToken,
				telegram.WithBaseURI(rsrv.URL),
				telegram.WithSleeper(func(_ context.Context, d time.Duration) error {
					sleeps = append(sleeps, int64(d/time.Second))
					return nil
				}),
			)
			if err != nil {
				t.Fatalf("NewClient: %v", err)
			}
			resp, err := rclient.SendMessage(ctx, telegram.NewPayload(
				telegram.Entry{Key: "chat_id", Value: 12345},
				telegram.Entry{Key: "text", Value: "Hi"},
			))
			if spec.expectErr {
				wantMsg := rc["outcome"].(map[string]any)["message"].(string)
				if !errors.Is(err, telegram.ErrAPI) || err.Error() != wantMsg {
					t.Fatalf("err = %v, want %q", err, wantMsg)
				}
			} else if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if spec.expectResp {
				if !reflect.DeepEqual(resp, rc["response"]) {
					t.Fatalf("resp = %#v, want %#v", resp, rc["response"])
				}
			}
			rmu.Lock()
			gotAttempts := int64(len(*rcap))
			rmu.Unlock()
			if gotAttempts != rc["attempts"].(int64) {
				t.Fatalf("attempts = %d, want %d", gotAttempts, rc["attempts"])
			}
			wantSleepsAny := rc["sleeps"].([]any)
			wantSleeps := make([]int64, len(wantSleepsAny))
			for i, s := range wantSleepsAny {
				wantSleeps[i] = s.(int64)
			}
			if len(sleeps) != 0 || len(wantSleeps) != 0 {
				if !reflect.DeepEqual(sleeps, wantSleeps) {
					t.Fatalf("sleeps = %v, want %v", sleeps, wantSleeps)
				}
			}
		})
	}

	// client:decode-response
	decCase := cases["client:decode-response"]
	validDecoded, err := telegram.DecodeResponse([]byte(`{"ok":true,"result":{"message_id":123}}`))
	if err != nil {
		t.Fatalf("DecodeResponse valid: %v", err)
	}
	if !reflect.DeepEqual(validDecoded, decCase["valid"]) {
		t.Fatalf("DecodeResponse valid = %#v, want %#v", validDecoded, decCase["valid"])
	}
	if _, err := telegram.DecodeResponse([]byte(`{invalid json`)); !errors.Is(err, telegram.ErrInvalidResponse) {
		t.Fatalf("DecodeResponse invalid err = %v, want ErrInvalidResponse", err)
	}
}

func TestClientMultipartWireEncoding(t *testing.T) {
	var gotCT string
	var gotParts []struct {
		name     string
		filename string
		ct       string
		body     string
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotCT = r.Header.Get("Content-Type")
		mediaType, params, err := mime.ParseMediaType(gotCT)
		if err != nil || mediaType != "multipart/form-data" {
			http.Error(w, "bad content type", http.StatusBadRequest)
			return
		}
		mr := multipart.NewReader(r.Body, params["boundary"])
		for {
			p, err := mr.NextPart()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			b, _ := io.ReadAll(p)
			gotParts = append(gotParts, struct {
				name     string
				filename string
				ct       string
				body     string
			}{
				name:     p.FormName(),
				filename: p.FileName(),
				ct:       p.Header.Get("Content-Type"),
				body:     string(b),
			})
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":{"message_id":55}}`)
	}))
	t.Cleanup(srv.Close)

	client, err := telegram.NewClient(syntheticToken, telegram.WithBaseURI(srv.URL))
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}

	f := telegram.NewFile("Attached").
		To(12345).
		FileBytes([]byte("PDF-BYTES"), telegram.FileTypeDocument, `../../evil\path/invoice.pdf`)
	res, err := client.Send(context.Background(), f.Envelope())
	if err != nil {
		t.Fatalf("Send multipart file: %v", err)
	}
	if res.Response["ok"] != true {
		t.Fatalf("unexpected response: %#v", res.Response)
	}
	if !strings.HasPrefix(gotCT, "multipart/form-data; boundary=") {
		t.Fatalf("unexpected Content-Type: %q", gotCT)
	}
	foundFile := false
	for _, p := range gotParts {
		if p.name == "document" {
			foundFile = true
			if p.filename != "invoice.pdf" {
				t.Fatalf("expected basename-only filename invoice.pdf, got %q", p.filename)
			}
			if p.ct != "application/octet-stream" {
				t.Fatalf("expected application/octet-stream, got %q", p.ct)
			}
			if p.body != "PDF-BYTES" {
				t.Fatalf("unexpected body %q", p.body)
			}
		}
	}
	if !foundFile {
		t.Fatalf("document part not found in %#v", gotParts)
	}

	// Verify EditMessageMediaMultipart sends multipart content-type too.
	gotParts = nil
	_, err = client.EditMessageMediaMultipart(context.Background(), []telegram.MultipartPart{
		{Name: "chat_id", Value: 12345},
		{Name: "message_id", Value: 10},
		{Name: "media", Value: `{"type":"photo","media":"attach://file0"}`},
		{Name: "file0", Bytes: []byte("IMG"), Filename: "img.jpg", IsFile: true},
	})
	if err != nil {
		t.Fatalf("EditMessageMediaMultipart: %v", err)
	}
	if len(gotParts) != 4 || gotParts[3].filename != "img.jpg" {
		t.Fatalf("unexpected editMessageMedia parts: %#v", gotParts)
	}

	// Verify FetchUpdates sends getUpdates cleanly on a form server.
	formSrv, formCap, formMu := startMockTelegramServer(t, func(_ int, _ capturedReq, w http.ResponseWriter) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"ok":true,"result":[]}`)
	})
	formClient, err := telegram.NewClient(syntheticToken, telegram.WithBaseURI(formSrv.URL))
	if err != nil {
		t.Fatalf("NewClient form: %v", err)
	}
	if _, err := formClient.FetchUpdates(context.Background(), telegram.NewUpdates().Limit(10).Latest()); err != nil {
		t.Fatalf("FetchUpdates: %v", err)
	}
	formMu.Lock()
	if len(*formCap) != 1 || (*formCap)[0].Form["limit"] != "10" || (*formCap)[0].Form["offset"] != "-1" {
		formMu.Unlock()
		t.Fatalf("unexpected FetchUpdates request: %#v", *formCap)
	}
	formMu.Unlock()

	// Verify null multipart part is preserved as empty string.
	_, body, err := telegram.EncodeMultipart([]telegram.MultipartPart{
		{Name: "opt", Value: nil},
	})
	if err != nil || !strings.Contains(string(body), `name="opt"`) {
		t.Fatalf("EncodeMultipart nil part failed: %v", err)
	}
	var unused json.RawMessage
	_ = unused
}
