package telegramtest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/bowerbird-si/laravel-go-telegram"
	"github.com/bowerbird-si/laravel-go-telegram/telegramtest"
)

func TestFakeRecordsSendsDraftsAndScriptedFailures(t *testing.T) {
	t.Parallel()
	fake := telegramtest.New()
	fake.AssertNothingSent(t)

	// Plain message.
	res, err := fake.Send(context.Background(), telegram.NewMessage("Hello").To(12345).Envelope())
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if res.Response["ok"] != true {
		t.Fatalf("unexpected response: %#v", res.Response)
	}
	fake.AssertSentTimes(t, 1)
	fake.AssertSentToInt(t, 12345, func(r telegramtest.SentRecord) bool {
		return r.Text() == "Hello" && r.Method == "sendMessage"
	})

	// Draft returns result: true (matching Telegram's sendRichMessageDraft reply).
	draft := telegram.NewRichMessageDraft("Streaming...").To(12345).DraftID(7)
	draftRes, err := fake.Send(context.Background(), draft.Envelope())
	if err != nil {
		t.Fatalf("Send draft: %v", err)
	}
	if draftRes.Response["result"] != true {
		t.Fatalf("expected draft result == true, got %#v", draftRes.Response["result"])
	}

	// FinalizeDraft records sendRichMessage without draft_id.
	if _, err := fake.FinalizeDraft(context.Background(), draft); err != nil {
		t.Fatalf("FinalizeDraft: %v", err)
	}
	fake.AssertSent(t, func(r telegramtest.SentRecord) bool {
		return r.Finalized && r.Method == "sendRichMessage" && !r.Payload.Has("draft_id")
	})

	// FailureRateLimited sets RetryAfter.
	fake.FailChatInt(99999, telegramtest.FailureRateLimited(42))
	_, err = fake.Send(context.Background(), telegram.NewMessage("Limit").To(99999).Envelope())
	var apiErr *telegram.APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %v", err)
	}
	if apiErr.StatusCode != 429 || apiErr.RetryAfter == nil || *apiErr.RetryAfter != 42 {
		t.Fatalf("unexpected rate-limit error: %#v", apiErr)
	}

	// Updates response is deep-cloned so caller mutations do not affect subsequent fetches.
	src := map[string]any{"ok": true, "result": []any{map[string]any{"update_id": 1}}}
	fake.SetUpdatesResponse(src)
	src["result"].([]any)[0].(map[string]any)["update_id"] = 99
	upd1, err := fake.FetchUpdates(context.Background(), telegram.NewUpdates().Latest())
	if err != nil || upd1["ok"] != true {
		t.Fatalf("FetchUpdates: %v, %#v", err, upd1)
	}
	upd1["result"].([]any)[0].(map[string]any)["update_id"] = 42
	upd2, err := fake.FetchUpdates(context.Background(), telegram.NewUpdates().Latest())
	if err != nil || upd2["result"].([]any)[0].(map[string]any)["update_id"] != 1 {
		t.Fatalf("FetchUpdates aliased nested map: %#v", upd2)
	}
	// Cyclic map and map nested inside array do not overflow or alias.
	arrMap := [1]map[string]any{{"id": 1}}
	fake.SetUpdatesResponse(map[string]any{"ok": true, "arr": arrMap})
	arrMap[0]["id"] = 99
	arrOut, err := fake.FetchUpdates(context.Background(), telegram.NewUpdates())
	if err != nil || arrOut["arr"].([1]map[string]any)[0]["id"] != 1 {
		t.Fatalf("FetchUpdates aliased array nested map: %#v", arrOut)
	}
	type recMap map[string]any
	cyc := recMap{}
	cyc["self"] = cyc
	fake.SetUpdatesResponse(map[string]any{"ok": true, "cycle": cyc})

	fake.Reset()
	fake.AssertNothingSent(t)
}
