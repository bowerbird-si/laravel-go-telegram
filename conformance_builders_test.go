package telegram_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/bowerbird-si/laravel-go-telegram"
)

type fixtureFile struct {
	Cases []json.RawMessage `json:"cases"`
}

func loadCasesByID(t *testing.T, name string) map[string]map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "conformance", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	var ff fixtureFile
	if err := json.Unmarshal(raw, &ff); err != nil {
		t.Fatalf("parse fixture %s: %v", name, err)
	}
	out := make(map[string]map[string]any, len(ff.Cases))
	for _, c := range ff.Cases {
		m := decodeJSONObject(t, c)
		id, _ := m["id"].(string)
		if id == "" {
			t.Fatalf("fixture %s has case without id", name)
		}
		out[id] = m
	}
	return out
}

func decodeJSONObject(t *testing.T, data []byte) map[string]any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("expected JSON object, got %T", v)
	}
	return normalizeValue(t, m).(map[string]any)
}

func decodeJSONValue(t *testing.T, data []byte) any {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatalf("decode json value %q: %v", string(data), err)
	}
	return normalizeValue(t, v)
}

func normalizeValue(t *testing.T, v any) any {
	t.Helper()
	switch x := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = normalizeValue(t, val)
		}
		return out
	case []any:
		out := make([]any, len(x))
		for i, elem := range x {
			out[i] = normalizeValue(t, elem)
		}
		return out
	case json.Number:
		s := x.String()
		if !strings.ContainsAny(s, ".eE") {
			if i, err := x.Int64(); err == nil {
				return i
			}
		}
		f, err := x.Float64()
		if err != nil {
			t.Fatalf("parse json.Number %q: %v", s, err)
		}
		return f
	case int:
		return int64(x)
	default:
		return x
	}
}

var embeddedJSONFields = map[string]bool{
	"reply_markup":                 true,
	"ephemeral_message_parameters": true,
	"reply_parameters":             true,
	"suggested_post_parameters":    true,
	"entities":                     true,
	"link_preview_options":         true,
	"caption_entities":             true,
	"options":                      true,
	"description_entities":         true,
	"explanation_entities":         true,
	"correct_option_ids":           true,
	"country_codes":                true,
	"media":                        true,
	"explanation_media":            true,
	"rich_message":                 true,
}

func assertPayloadMatchesFixture(t *testing.T, caseID string, got telegram.Payload, want any) {
	t.Helper()
	gotRaw, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("%s: marshal got payload: %v", caseID, err)
	}
	gotMap := decodeJSONObject(t, gotRaw)
	wantMap, ok := want.(map[string]any)
	if !ok {
		t.Fatalf("%s: expected fixture payload object, got %T", caseID, want)
	}
	assertMapsEqualWithEmbeddedJSON(t, caseID, gotMap, wantMap)
}

func assertMapsEqualWithEmbeddedJSON(t *testing.T, caseID string, gotMap, wantMap map[string]any) {
	t.Helper()
	if len(gotMap) != len(wantMap) {
		t.Fatalf("%s: key count mismatch\ngot:  %#v\nwant: %#v", caseID, gotMap, wantMap)
	}
	for k, wv := range wantMap {
		gv, ok := gotMap[k]
		if !ok {
			t.Fatalf("%s: missing key %q in got payload %#v", caseID, k, gotMap)
		}
		if embeddedJSONFields[k] {
			gs, gok := gv.(string)
			ws, wok := wv.(string)
			if gok && wok {
				gj := decodeJSONValue(t, []byte(gs))
				wj := decodeJSONValue(t, []byte(ws))
				if !reflect.DeepEqual(gj, wj) {
					t.Fatalf("%s: embedded JSON mismatch for %q\ngot:  %s\nwant: %s", caseID, k, gs, ws)
				}
				continue
			}
		}
		if !reflect.DeepEqual(gv, wv) {
			t.Fatalf("%s: value mismatch for key %q\ngot:  %#v (%T)\nwant: %#v (%T)", caseID, k, gv, gv, wv, wv)
		}
	}
}

func assertMultipartMatchesFixture(t *testing.T, caseID string, got []telegram.MultipartPart, want any) {
	t.Helper()
	wantSlice, ok := want.([]any)
	if !ok {
		t.Fatalf("%s: expected fixture multipart array, got %T", caseID, want)
	}
	if len(got) != len(wantSlice) {
		t.Fatalf("%s: multipart part count mismatch: got %d, want %d\ngot:  %#v\nwant: %#v", caseID, len(got), len(wantSlice), got, wantSlice)
	}
	for i, item := range wantSlice {
		wm := item.(map[string]any)
		gp := got[i]
		wantName := wm["name"].(string)
		if gp.Name != wantName {
			t.Fatalf("%s: part[%d] name = %q, want %q", caseID, i, gp.Name, wantName)
		}
		wantFilename, _ := wm["filename"].(string)
		if gp.Filename != wantFilename {
			t.Fatalf("%s: part[%d] (%s) filename = %q, want %q", caseID, i, gp.Name, gp.Filename, wantFilename)
		}
		wantContents := wm["contents"]
		if gp.IsFile {
			wantStr, ok := wantContents.(string)
			if !ok {
				t.Fatalf("%s: part[%d] expected string file contents, got %T", caseID, i, wantContents)
			}
			if string(gp.Bytes) != wantStr {
				t.Fatalf("%s: part[%d] bytes = %q, want %q", caseID, i, string(gp.Bytes), wantStr)
			}
		} else {
			gotNorm := normalizeValue(t, gp.Value)
			if embeddedJSONFields[gp.Name] {
				gs, gok := gotNorm.(string)
				ws, wok := wantContents.(string)
				if gok && wok {
					if !reflect.DeepEqual(decodeJSONValue(t, []byte(gs)), decodeJSONValue(t, []byte(ws))) {
						t.Fatalf("%s: part[%d] (%s) JSON mismatch\ngot:  %s\nwant: %s", caseID, i, gp.Name, gs, ws)
					}
					continue
				}
			}
			if !reflect.DeepEqual(gotNorm, wantContents) {
				t.Fatalf("%s: part[%d] (%s) contents = %#v (%T), want %#v (%T)", caseID, i, gp.Name, gotNorm, gotNorm, wantContents, wantContents)
			}
		}
	}
}

func TestConformanceEnums(t *testing.T) {
	cases := loadCasesByID(t, "enums.json")

	pmCase := cases["enum:parse-mode:cases"]
	wantPMs := pmCase["cases"].([]any)
	gotPMs := telegram.AllParseModes()
	if len(gotPMs) != len(wantPMs) {
		t.Fatalf("parse modes len = %d, want %d", len(gotPMs), len(wantPMs))
	}
	for i, item := range wantPMs {
		wantVal := item.(map[string]any)["value"].(string)
		if string(gotPMs[i]) != wantVal {
			t.Fatalf("parse mode[%d] = %q, want %q", i, gotPMs[i], wantVal)
		}
	}

	ftCase := cases["enum:file-type:cases"]
	wantFTs := ftCase["cases"].([]any)
	gotFTs := telegram.AllFileTypes()
	if len(gotFTs) != len(wantFTs) {
		t.Fatalf("file types len = %d, want %d", len(gotFTs), len(wantFTs))
	}
	for i, item := range wantFTs {
		wantVal := item.(map[string]any)["value"].(string)
		if string(gotFTs[i]) != wantVal {
			t.Fatalf("file type[%d] = %q, want %q", i, gotFTs[i], wantVal)
		}
		parsed, err := telegram.ParseFileType(wantVal)
		if err != nil || parsed != gotFTs[i] {
			t.Fatalf("ParseFileType(%q) = %q, %v", wantVal, parsed, err)
		}
	}
	gotMap := telegram.FileTypeMap()
	wantMap := ftCase["to_array"].(map[string]any)
	if len(gotMap) != len(wantMap) {
		t.Fatalf("FileTypeMap len = %d, want %d", len(gotMap), len(wantMap))
	}
	for k, wv := range wantMap {
		if gotMap[k] != wv.(string) {
			t.Fatalf("FileTypeMap[%q] = %q, want %q", k, gotMap[k], wv)
		}
	}
}

func TestConformanceSharedLogic(t *testing.T) {
	cases := loadCasesByID(t, "shared.json")

	// to:int
	mInt := telegram.NewMessage("Hi").To(12345)
	assertPayloadMatchesFixture(t, "shared:to:int", mInt.ToPayload(), cases["shared:to:int"]["payload"])
	if mInt.ToNotGiven() != cases["shared:to:int"]["to_not_given"].(bool) {
		t.Fatalf("shared:to:int toNotGiven mismatch")
	}

	// to:string
	mStr := telegram.NewMessage("Hi").ToUsername("@my_channel")
	assertPayloadMatchesFixture(t, "shared:to:string", mStr.ToPayload(), cases["shared:to:string"]["payload"])
	if mStr.ToNotGiven() != cases["shared:to:string"]["to_not_given"].(bool) {
		t.Fatalf("shared:to:string toNotGiven mismatch")
	}

	// to:not-given
	mNone := telegram.NewMessage("Hi")
	assertPayloadMatchesFixture(t, "shared:to:not-given", mNone.ToPayload(), cases["shared:to:not-given"]["payload"])
	if mNone.ToNotGiven() != cases["shared:to:not-given"]["to_not_given"].(bool) {
		t.Fatalf("shared:to:not-given toNotGiven mismatch")
	}
	// Explicit chat_id: nil still reports ToNotGiven() == true (PHP isset semantics).
	if !telegram.NewMessage("Hi").Options(map[string]any{"chat_id": nil}).ToNotGiven() {
		t.Fatalf("explicit chat_id: nil should report ToNotGiven() == true")
	}
	// Empty string chat_id is set (ToNotGiven() == false).
	if telegram.NewMessage("Hi").ToUsername("").ToNotGiven() {
		t.Fatalf("ToUsername(\"\") should report ToNotGiven() == false")
	}

	// parse_mode & normal
	assertPayloadMatchesFixture(t, "shared:parse-mode:enum-html",
		telegram.NewMessage("<b>Hi</b>").ParseMode(telegram.ParseModeHTML).ToPayload(),
		cases["shared:parse-mode:enum-html"]["payload"])
	assertPayloadMatchesFixture(t, "shared:parse-mode:enum-markdown-v2",
		telegram.NewMessage("Hi").ParseMode(telegram.ParseModeMarkdownV2).ToPayload(),
		cases["shared:parse-mode:enum-markdown-v2"]["payload"])
	assertPayloadMatchesFixture(t, "shared:parse-mode:string",
		telegram.NewMessage("Hi").ParseModeString("HTML").ToPayload(),
		cases["shared:parse-mode:string"]["payload"])
	assertPayloadMatchesFixture(t, "shared:normal",
		telegram.NewMessage("Plain").Normal().ToPayload(),
		cases["shared:normal"]["payload"])

	// keyboard
	assertPayloadMatchesFixture(t, "shared:keyboard:default",
		telegram.NewMessage("Pick").Keyboard("Option A").ToPayload(),
		cases["shared:keyboard:default"]["payload"])
	assertPayloadMatchesFixture(t, "shared:keyboard:contact-and-location",
		telegram.NewMessage("Share").
			Keyboard("Phone", telegram.WithColumns(2), telegram.WithRequestContact(true)).
			Keyboard("Where", telegram.WithColumns(2), telegram.WithRequestLocation(true)).
			Keyboard("Third", telegram.WithColumns(2)).
			ToPayload(),
		cases["shared:keyboard:contact-and-location"]["payload"])
	assertPayloadMatchesFixture(t, "shared:keyboard:zero-columns-clamped",
		telegram.NewMessage("Clamp").
			Keyboard("One", telegram.WithColumns(0)).
			Keyboard("Two", telegram.WithColumns(0)).
			ToPayload(),
		cases["shared:keyboard:zero-columns-clamped"]["payload"])

	// inline buttons
	assertPayloadMatchesFixture(t, "shared:button:url-default",
		telegram.NewMessage("Open").Button("Laravel", "https://laravel.com").ToPayload(),
		cases["shared:button:url-default"]["payload"])
	assertPayloadMatchesFixture(t, "shared:button:url-styled-and-emoji",
		telegram.NewMessage("Open").Button("Delete", "https://example.com",
			telegram.WithButtonStyle("danger"),
			telegram.WithButtonIconCustomEmojiID("5368324170671202286"),
		).ToPayload(),
		cases["shared:button:url-styled-and-emoji"]["payload"])
	assertPayloadMatchesFixture(t, "shared:button:callback-and-columns",
		telegram.NewMessage("Choose").
			ButtonWithCallback("Confirm", "confirm_action", telegram.WithButtonColumns(2), telegram.WithButtonStyle("success")).
			ButtonWithCallback("Info", "info_action", telegram.WithButtonColumns(2), telegram.WithButtonStyle("primary"), telegram.WithButtonIconCustomEmojiID("5368324170671202286")).
			ButtonWithCallback("Cancel", "cancel_action", telegram.WithButtonColumns(2)).
			ToPayload(),
		cases["shared:button:callback-and-columns"]["payload"])
	assertPayloadMatchesFixture(t, "shared:button:web-app",
		telegram.NewMessage("App").
			ButtonWithWebApp("Launch", "https://app.example.com",
				telegram.WithButtonStyle("primary"),
				telegram.WithButtonIconCustomEmojiID("12345"),
			).ToPayload(),
		cases["shared:button:web-app"]["payload"])
	assertPayloadMatchesFixture(t, "shared:button:disabled",
		telegram.NewMessage("Wait").
			DisabledButton("Unavailable",
				telegram.WithButtonStyle("danger"),
				telegram.WithButtonIconCustomEmojiID("99999"),
			).ToPayload(),
		cases["shared:button:disabled"]["payload"])
	assertPayloadMatchesFixture(t, "shared:button:zero-columns-clamped",
		telegram.NewMessage("Clamp").
			Button("A", "https://a.example", telegram.WithButtonColumns(0)).
			Button("B", "https://b.example", telegram.WithButtonColumns(0)).
			ToPayload(),
		cases["shared:button:zero-columns-clamped"]["payload"])

	// force_reply
	assertPayloadMatchesFixture(t, "shared:force-reply:after-inline-buttons",
		telegram.NewMessage("Reply").Button("Docs", "https://example.com").ForceReply().ToPayload(),
		cases["shared:force-reply:after-inline-buttons"]["payload"])
	assertPayloadMatchesFixture(t, "shared:force-reply:before-keyboard",
		telegram.NewMessage("Reply").ForceReply().Keyboard("Yes").ToPayload(),
		cases["shared:force-reply:before-keyboard"]["payload"])
	assertPayloadMatchesFixture(t, "shared:force-reply:false",
		telegram.NewMessage("Reply").Button("Docs", "https://example.com").ForceReply(false).ToPayload(),
		cases["shared:force-reply:false"]["payload"])
	assertPayloadMatchesFixture(t, "shared:force-reply:without-markup",
		telegram.NewMessage("Reply").ForceReply().ToPayload(),
		cases["shared:force-reply:without-markup"]["payload"])
	assertPayloadMatchesFixture(t, "shared:force-reply:non-button-markup",
		telegram.NewMessage("Reply").KeyboardMarkup(map[string]any{"remove_keyboard": true}).ForceReply().ToPayload(),
		cases["shared:force-reply:non-button-markup"]["payload"])

	// send options
	assertPayloadMatchesFixture(t, "shared:send-options:all",
		telegram.NewMessage("Options").
			To(12345).
			DisableNotification().
			BusinessConnectionID("biz-123").
			MessageThreadID(10).
			DirectMessagesTopicID(11).
			ProtectContent().
			AllowPaidBroadcast().
			MessageEffectID("effect-123").
			ReplyParameters(map[string]any{"message_id": 99}).
			SuggestedPostParameters(map[string]any{"price": 100}).
			ToPayload(),
		cases["shared:send-options:all"]["payload"])

	// ephemeral
	assertPayloadMatchesFixture(t, "shared:ephemeral:merged",
		telegram.NewMessage("Secret").
			EphemeralMessageParameters(map[string]any{"custom": 1}).
			ReceiverUserID(42).
			CallbackQueryID("cbq-7").
			ReplaceCallbackQueryMessage().
			ToPayload(),
		cases["shared:ephemeral:merged"]["payload"])

	// options merge
	assertPayloadMatchesFixture(t, "shared:options:merge",
		telegram.NewMessage("Hello").
			To(12345).
			Options(map[string]any{"disable_web_page_preview": true, "foo": "bar"}).
			ToPayload(),
		cases["shared:options:merge"]["payload"])

	// token state
	tokCase := cases["shared:token:state"]
	if telegram.NewMessage("Hi").HasToken() != tokCase["without_token"].(bool) {
		t.Fatalf("without_token mismatch")
	}
	if telegram.NewMessage("Hi").Token("123456:SYNTHETIC-TEST-TOKEN").HasToken() != tokCase["with_token"].(bool) {
		t.Fatalf("with_token mismatch")
	}

	// sendWhen conditions
	swCase := cases["shared:send-when:conditions"]
	if telegram.NewMessage("Hi").CanSend() != swCase["default"].(bool) {
		t.Fatalf("sendWhen default mismatch")
	}
	if telegram.NewMessage("Hi").SendWhen(true).CanSend() != swCase["bool_true"].(bool) {
		t.Fatalf("sendWhen bool_true mismatch")
	}
	if telegram.NewMessage("Hi").SendWhen(false).CanSend() != swCase["bool_false"].(bool) {
		t.Fatalf("sendWhen bool_false mismatch")
	}
	if telegram.NewMessage("Hi").SendWhenFunc(func() bool { return true }).CanSend() != swCase["closure_true"].(bool) {
		t.Fatalf("sendWhen closure_true mismatch")
	}
	if telegram.NewMessage("Hi").SendWhenFunc(func() bool { return false }).CanSend() != swCase["closure_false"].(bool) {
		t.Fatalf("sendWhen closure_false mismatch")
	}

	// conditionable when
	assertPayloadMatchesFixture(t, "shared:conditionable:when",
		telegram.NewMessage("Hello").
			When(true, func(m telegram.Message) telegram.Message { return m.Button("One", "https://one.example") }).
			When(false, func(m telegram.Message) telegram.Message { return m.Button("Two", "https://two.example") }).
			ToPayload(),
		cases["shared:conditionable:when"]["payload"])
}

func TestConformanceMessagesAndChunking(t *testing.T) {
	cases := loadCasesByID(t, "message.json")

	assertPayloadMatchesFixture(t, "message:create:empty",
		telegram.NewMessage().ToPayload(),
		cases["message:create:empty"]["payload"])
	assertPayloadMatchesFixture(t, "message:create:content",
		telegram.NewMessage("Hello world!").ToPayload(),
		cases["message:create:content"]["payload"])

	mLimit := telegram.NewMessage().ContentWithLimit("Hello", 10)
	assertPayloadMatchesFixture(t, "message:content:with-limit", mLimit.ToPayload(), cases["message:content:with-limit"]["payload"])
	if int64(mLimit.ChunkSize()) != cases["message:content:with-limit"]["chunk_size"].(int64) {
		t.Fatalf("chunk_size mismatch: got %d", mLimit.ChunkSize())
	}
	if mLimit.ShouldChunk() != cases["message:content:with-limit"]["should_chunk"].(bool) {
		t.Fatalf("should_chunk mismatch")
	}
	if txt, ok := mLimit.GetPayloadValue("text"); !ok || txt != "Hello" {
		t.Fatalf("GetPayloadValue(\"text\") = %v, %v; want Hello, true", txt, ok)
	}

	assertPayloadMatchesFixture(t, "message:line-and-line-if",
		telegram.NewMessage().
			Line("First line").
			LineIf(true, "Second line").
			LineIf(false, "Skipped").
			Line("Third line").
			ToPayload(),
		cases["message:line-and-line-if"]["payload"])

	assertPayloadMatchesFixture(t, "message:escaped-line:markdown-legacy",
		telegram.NewMessage().EscapedLine("_*`[.!-(){}\\").ToPayload(),
		cases["message:escaped-line:markdown-legacy"]["payload"])
	assertPayloadMatchesFixture(t, "message:escaped-line:markdown-v2",
		telegram.NewMessage().ParseMode(telegram.ParseModeMarkdownV2).EscapedLine("Hello_world! v2.0 (beta) C:\\path").ToPayload(),
		cases["message:escaped-line:markdown-v2"]["payload"])
	assertPayloadMatchesFixture(t, "message:escaped-line:html",
		telegram.NewMessage().ParseMode(telegram.ParseModeHTML).EscapedLine("<b>Hello_world!</b>").ToPayload(),
		cases["message:escaped-line:html"]["payload"])
	assertPayloadMatchesFixture(t, "message:escaped-line:normal",
		telegram.NewMessage().Normal().EscapedLine("Hello_world! *raw*").ToPayload(),
		cases["message:escaped-line:normal"]["payload"])

	escCase := cases["message:escape-markdown:all-special"]
	input := escCase["input"].(string)
	if got := telegram.EscapeMarkdown(input); got != escCase["markdown_v2"].(string) {
		t.Fatalf("EscapeMarkdown mismatch: got %q, want %q", got, escCase["markdown_v2"])
	}
	if got := telegram.EscapeLegacyMarkdown(input); got != escCase["legacy"].(string) {
		t.Fatalf("EscapeLegacyMarkdown mismatch: got %q, want %q", got, escCase["legacy"])
	}

	assertPayloadMatchesFixture(t, "message:entities-and-link-preview",
		telegram.NewMessage("Laravel").
			Entities([]map[string]any{{"offset": 0, "length": 7, "type": "bold"}}).
			LinkPreviewOptions(map[string]any{"is_disabled": true}).
			ToPayload(),
		cases["message:entities-and-link-preview"]["payload"])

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
		c := cases[id]
		text := c["text"].(string)
		limit := int(c["limit"].(int64))
		wantRaw := c["chunks"].([]any)
		want := make([]string, len(wantRaw))
		for i, item := range wantRaw {
			want[i] = item.(string)
		}
		got := telegram.NewMessage(text).Chunk(limit).Chunks()
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: chunks mismatch\ngot:  %#v\nwant: %#v", id, got, want)
		}
	}
}

func TestConformanceFiles(t *testing.T) {
	cases := loadCasesByID(t, "file.json")

	// file:create:empty
	fEmpty := telegram.NewFile()
	assertPayloadMatchesFixture(t, "file:create:empty", fEmpty.ToPayload(), cases["file:create:empty"]["payload"])
	if string(fEmpty.Type()) != cases["file:create:empty"]["type"].(string) || fEmpty.HasFile() != cases["file:create:empty"]["has_file"].(bool) {
		t.Fatalf("file:create:empty metadata mismatch")
	}

	// file:url:document
	fURLDoc := telegram.NewFile("Spec").To(12345).Document("https://example.com/spec.pdf")
	assertPayloadMatchesFixture(t, "file:url:document", fURLDoc.ToPayload(), cases["file:url:document"]["payload"])
	if string(fURLDoc.Type()) != "document" || fURLDoc.HasFile() {
		t.Fatalf("file:url:document metadata mismatch")
	}

	// file:file-id:photo
	fIDPhoto := telegram.NewFile("Look").To(12345).Photo("AgACAgIAAxkBAAIB_123-abc")
	assertPayloadMatchesFixture(t, "file:file-id:photo", fIDPhoto.ToPayload(), cases["file:file-id:photo"]["payload"])
	if string(fIDPhoto.Type()) != "photo" || fIDPhoto.HasFile() {
		t.Fatalf("file:file-id:photo metadata mismatch")
	}

	// file:explicit-file-id-and-url
	expCase := cases["file:explicit-file-id-and-url"]
	assertPayloadMatchesFixture(t, "file:explicit-file-id-and-url (file_id)",
		telegram.NewFile("By ID").FileID("ABC_123-xyz", telegram.FileTypeAudio).ToPayload(),
		expCase["file_id_payload"])
	assertPayloadMatchesFixture(t, "file:explicit-file-id-and-url (url)",
		telegram.NewFile("By URL").URL("https://example.com/clip.mp4", telegram.FileTypeVideo).ToPayload(),
		expCase["url_payload"])

	if err := telegram.NewFile().FileID("not/valid").Err(); !errors.Is(err, telegram.ErrInvalidFileIdentifier) || err.Error() != expCase["invalid_file_id"].(map[string]any)["message"].(string) {
		t.Fatalf("invalid_file_id err = %v", err)
	}
	if err := telegram.NewFile().URL("not a url").Err(); !errors.Is(err, telegram.ErrInvalidFileIdentifier) || err.Error() != expCase["invalid_url"].(map[string]any)["message"].(string) {
		t.Fatalf("invalid_url err = %v", err)
	}
	if err := telegram.NewFile().FileByType("https://example.com/x.pdf", "unknown_type").Err(); !errors.Is(err, telegram.ErrInvalidFileType) || err.Error() != expCase["invalid_type"].(map[string]any)["message"].(string) {
		t.Fatalf("invalid_type err = %v", err)
	}
	if err := telegram.NewFile().File("invalid/path/with/slashes", telegram.FileTypeDocument).Err(); !errors.Is(err, telegram.ErrInvalidFileIdentifier) || err.Error() != expCase["invalid_identifier"].(map[string]any)["message"].(string) {
		t.Fatalf("invalid_identifier err = %v", err)
	}

	// file:all-type-helpers
	helpers := cases["file:all-type-helpers"]
	assertPayloadMatchesFixture(t, "file:all-type-helpers:photo", telegram.NewFile("c").Photo("https://example.com/p.jpg").ToPayload(), helpers["photo"])
	assertPayloadMatchesFixture(t, "file:all-type-helpers:audio", telegram.NewFile("c").Audio("https://example.com/a.mp3").ToPayload(), helpers["audio"])
	assertPayloadMatchesFixture(t, "file:all-type-helpers:document", telegram.NewFile("c").Document("https://example.com/d.pdf").ToPayload(), helpers["document"])
	assertPayloadMatchesFixture(t, "file:all-type-helpers:video", telegram.NewFile("c").Video("https://example.com/v.mp4").ToPayload(), helpers["video"])
	assertPayloadMatchesFixture(t, "file:all-type-helpers:animation", telegram.NewFile("c").Animation("https://example.com/g.gif").ToPayload(), helpers["animation"])
	assertPayloadMatchesFixture(t, "file:all-type-helpers:voice", telegram.NewFile("c").Voice("https://example.com/v.ogg").ToPayload(), helpers["voice"])
	assertPayloadMatchesFixture(t, "file:all-type-helpers:video_note", telegram.NewFile("c").VideoNote("https://example.com/vn.mp4").ToPayload(), helpers["video_note"])
	assertPayloadMatchesFixture(t, "file:all-type-helpers:sticker", telegram.NewFile("c").Sticker("https://example.com/s.webp").ToPayload(), helpers["sticker"])
	assertPayloadMatchesFixture(t, "file:all-type-helpers:live_photo", telegram.NewFile("c").LivePhoto("https://example.com/lp.jpg").ToPayload(), helpers["live_photo"])

	// file:caption-options
	assertPayloadMatchesFixture(t, "file:caption-options",
		telegram.NewFile("Caption").
			Photo("https://example.com/p.jpg").
			CaptionEntities([]map[string]any{{"offset": 0, "length": 7, "type": "italic"}}).
			ShowCaptionAboveMedia().
			ToPayload(),
		cases["file:caption-options"]["payload"])

	// file:multipart:raw-bytes-with-filename
	fRaw := telegram.NewFile("Attached").To(12345).Document("Hello Text Content", "hello.txt")
	if !fRaw.HasFile() {
		t.Fatalf("expected HasFile() == true")
	}
	parts, err := fRaw.ToMultipart()
	if err != nil {
		t.Fatalf("ToMultipart raw: %v", err)
	}
	assertMultipartMatchesFixture(t, "file:multipart:raw-bytes-with-filename", parts, cases["file:multipart:raw-bytes-with-filename"]["payload"])

	// file:multipart:local-file
	tmpDir := t.TempDir()
	samplePath := filepath.Join(tmpDir, "sample.txt")
	if err := os.WriteFile(samplePath, []byte("Sample file bytes for Telegram parity"), 0o600); err != nil {
		t.Fatalf("write sample file: %v", err)
	}
	fLocal := telegram.NewFile("From disk").To(12345).Document(samplePath)
	if !fLocal.HasFile() {
		t.Fatalf("expected HasFile() == true for local file")
	}
	localParts, err := fLocal.ToMultipart()
	if err != nil {
		t.Fatalf("ToMultipart local: %v", err)
	}
	assertMultipartMatchesFixture(t, "file:multipart:local-file", localParts, cases["file:multipart:local-file"]["payload"])

	// file:multipart:strips-caption-for-video-note
	fVN := telegram.NewFile("Should be stripped").File("video-bytes", telegram.FileTypeVideoNote, "note.mp4")
	vnParts, err := fVN.ToMultipart()
	if err != nil {
		t.Fatalf("ToMultipart video_note: %v", err)
	}
	assertMultipartMatchesFixture(t, "file:multipart:strips-caption-for-video-note", vnParts, cases["file:multipart:strips-caption-for-video-note"]["payload"])
}

func TestConformanceOtherBuilders(t *testing.T) {
	cases := loadCasesByID(t, "builders.json")

	assertPayloadMatchesFixture(t, "location:full",
		telegram.NewLocation(38.8951, -77.0364).
			To(12345).
			HorizontalAccuracy(10.5).
			LivePeriod(300).
			Heading(90).
			ProximityAlertRadius(500).
			ToPayload(),
		cases["location:full"]["payload"])

	assertPayloadMatchesFixture(t, "location:string-coords",
		telegram.NewLocationStrings("38.8951", "-77.0364").To(12345).ToPayload(),
		cases["location:string-coords"]["payload"])

	assertPayloadMatchesFixture(t, "venue:full",
		telegram.NewVenue(38.8951, -77.0364, "Grand Palace", "Bangkok, Thailand").
			To(12345).
			FoursquareID("fsq-1").
			FoursquareType("arts_entertainment/default").
			GooglePlaceID("gp-1").
			GooglePlaceType("tourist_attraction").
			ToPayload(),
		cases["venue:full"]["payload"])

	assertPayloadMatchesFixture(t, "contact:full",
		telegram.NewContact("+12025550123").
			To(12345).
			FirstName("Jane").
			LastName("Placeholder").
			VCard("BEGIN:VCARD").
			ToPayload(),
		cases["contact:full"]["payload"])

	assertPayloadMatchesFixture(t, "dice:default-empty",
		telegram.NewDice().To(12345).ToPayload(),
		cases["dice:default-empty"]["payload"])

	assertPayloadMatchesFixture(t, "dice:with-emoji",
		telegram.NewDice("🎯").To(12345).ToPayload(),
		cases["dice:with-emoji"]["payload"])

	assertPayloadMatchesFixture(t, "poll:basic",
		telegram.NewPoll("Favourite language?").
			To(12345).
			Choices("Rust", "Go").
			ToPayload(),
		cases["poll:basic"]["payload"])

	assertPayloadMatchesFixture(t, "poll:full-quiz",
		telegram.NewPoll("2 + 2 = ?").
			To(12345).
			ChoiceOptions(
				telegram.PollChoice("3"),
				telegram.PollChoiceMap(map[string]any{"text": "4", "text_parse_mode": "HTML"}),
			).
			Description("Math *check*").
			DescriptionParseMode(telegram.ParseModeMarkdown).
			DescriptionEntities([]map[string]any{{"offset": 0, "length": 4, "type": "bold"}}).
			Explanation("Four is correct").
			ExplanationParseMode(telegram.ParseModeHTML).
			ExplanationEntities([]map[string]any{{"offset": 0, "length": 4, "type": "italic"}}).
			Quiz(1).
			AllowsRevoting().
			ShuffleOptions().
			AllowAddingOptions().
			HideResultsUntilCloses().
			MembersOnly().
			CountryCodes([]string{"NL", "BE"}).
			IsAnonymous(false).
			AllowsMultipleAnswers().
			OpenPeriod(120).
			CloseDate(1800000000).
			Media(map[string]any{"type": "photo", "media": "https://example.com/q.jpg"}).
			ExplanationMedia(map[string]any{"type": "photo", "media": "https://example.com/e.jpg"}).
			ToPayload(),
		cases["poll:full-quiz"]["payload"])

	assertPayloadMatchesFixture(t, "updates:builder",
		telegram.NewUpdates().
			Limit(5).
			Latest().
			Options(map[string]any{"timeout": 2}).
			ToPayload(),
		cases["updates:builder"]["payload"])
}

func TestConformanceMediaGroups(t *testing.T) {
	cases := loadCasesByID(t, "media_group.json")

	mgRemote := telegram.NewMediaGroup().
		To(12345).
		Photo("https://example.com/one.jpg", telegram.WithCaption("First")).
		Video("https://example.com/clip.mp4", telegram.WithCaption("Clip")).
		Audio("https://example.com/tune.mp3").
		Document("https://example.com/spec.pdf").
		LivePhoto("https://example.com/live.jpg", telegram.WithCaption("Live"))
	if mgRemote.HasAttachments() {
		t.Fatalf("expected HasAttachments() == false")
	}
	assertPayloadMatchesFixture(t, "media-group:remote-items-with-parse-mode",
		mgRemote.ToPayload(),
		cases["media-group:remote-items-with-parse-mode"]["payload"])

	mgNormal := telegram.NewMediaGroup().
		Normal().
		To(12345).
		Photo("https://example.com/one.jpg", telegram.WithCaption("Plain caption"))
	assertPayloadMatchesFixture(t, "media-group:normal-omits-caption-parse-mode",
		mgNormal.ToPayload(),
		cases["media-group:normal-omits-caption-parse-mode"]["payload"])

	mgAllowed := telegram.NewMediaGroup().
		To(12345).
		BusinessConnectionID("biz-1").
		MessageThreadID(7).
		DirectMessagesTopicID(8).
		DisableNotification().
		ProtectContent().
		AllowPaidBroadcast().
		MessageEffectID("fx-1").
		ReplyParameters(map[string]any{"message_id": 10}).
		SuggestedPostParameters(map[string]any{"price": 5}).
		Options(map[string]any{"ignored_key": "dropped"}).
		Photo("https://example.com/one.jpg")
	assertPayloadMatchesFixture(t, "media-group:allowed-payload-filtering",
		mgAllowed.ToPayload(),
		cases["media-group:allowed-payload-filtering"]["payload"])

	mgMultipart := telegram.NewMediaGroup().
		To(12345).
		Photo("raw-photo-bytes", telegram.WithCaption("Uploaded"), telegram.WithFilename("pic.jpg")).
		Document("raw-doc-bytes", telegram.WithFilename("doc.txt"))
	if !mgMultipart.HasAttachments() {
		t.Fatalf("expected HasAttachments() == true")
	}
	parts, err := mgMultipart.ToMultipart()
	if err != nil {
		t.Fatalf("MediaGroup.ToMultipart: %v", err)
	}
	assertMultipartMatchesFixture(t, "media-group:multipart-attachments", parts, cases["media-group:multipart-attachments"]["payload"])
}

func TestConformanceRichMessagesAndDraftBuilders(t *testing.T) {
	cases := loadCasesByID(t, "rich_message.json")

	assertPayloadMatchesFixture(t, "rich-message:empty",
		telegram.NewRichMessage().ToPayload(),
		cases["rich-message:empty"]["payload"])

	cMedia := cases["rich-message:content-flags-and-media"]
	assertPayloadMatchesFixture(t, "rich-message:content-flags-and-media",
		telegram.NewRichMessage("# Hello").
			To(12345).
			HTML("<h1>Hello</h1>").
			RTL().
			SkipEntityDetection().
			Media("hero_1", map[string]any{"type": "photo", "media": "https://example.com/a.jpg"}).
			ToPayload(),
		cMedia["payload"])

	if err := telegram.NewRichMessage().Media("", map[string]any{}).Err(); !errors.Is(err, telegram.ErrInvalidRichMessageMediaID) || err.Error() != cMedia["invalid_media_empty"].(map[string]any)["message"].(string) {
		t.Fatalf("invalid_media_empty err = %v", err)
	}
	if err := telegram.NewRichMessage().Media("bad/id", map[string]any{}).Err(); !errors.Is(err, telegram.ErrInvalidRichMessageMediaID) || err.Error() != cMedia["invalid_media_chars"].(map[string]any)["message"].(string) {
		t.Fatalf("invalid_media_chars err = %v", err)
	}
	if err := telegram.NewRichMessage().Media(strings.Repeat("a", 65), map[string]any{}).Err(); !errors.Is(err, telegram.ErrInvalidRichMessageMediaID) || err.Error() != cMedia["invalid_media_long"].(map[string]any)["message"].(string) {
		t.Fatalf("invalid_media_long err = %v", err)
	}

	assertPayloadMatchesFixture(t, "rich-message:all-blocks",
		telegram.NewRichMessage().
			To(12345).
			Paragraph("Simple paragraph").
			Heading("Title", 2).
			Preformatted("fn main() {}", "rust").
			Preformatted("plain code").
			Footer("Footer text").
			Divider().
			Math("E = mc^2").
			Anchor("section-1").
			Blockquote("Quoted text", "Author").
			ExpandableBlockquote("Long quote", "Source").
			Pullquote("Highlight", "Credit").
			Details("Summary", []map[string]any{{"type": "paragraph", "text": "Body"}}, true).
			Table(
				[][]map[string]any{{{"text": "Cell"}}},
				telegram.WithTableBordered(true),
				telegram.WithTableStriped(true),
				telegram.WithTableCompact(true),
				telegram.WithTableCaption("Table caption"),
			).
			ListBlock([]any{
				"Item 1",
				map[string]any{"blocks": []map[string]any{{"type": "paragraph", "text": "Item 2"}}},
			}).
			Buttons([]map[string]any{{"text": "Click", "url": "https://example.com"}}, "center").
			Thinking("Reasoning...").
			Map(52.3676, 4.9041, 12, 320, 240).
			PhotoBlock(map[string]any{"media": "https://example.com/p.jpg"}, map[string]any{"text": "Photo cap"}).
			VideoBlock(map[string]any{"media": "https://example.com/v.mp4"}).
			AudioBlock(map[string]any{"media": "https://example.com/a.mp3"}).
			DocumentBlock(map[string]any{"media": "https://example.com/d.pdf"}).
			AnimationBlock(map[string]any{"media": "https://example.com/g.gif"}).
			VoiceNoteBlock(map[string]any{"media": "https://example.com/vn.ogg"}).
			Block(map[string]any{"type": "collage", "items": []any{}}).
			ToPayload(),
		cases["rich-message:all-blocks"]["payload"])

	draftCase := cases["rich-message-draft:builder-and-errors"]
	draft := telegram.NewRichMessageDraft("Drafting...").
		To(12345).
		DraftID(7).
		CanStop().
		KeepOnStop()
	assertPayloadMatchesFixture(t, "rich-message-draft:builder-and-errors", draft.ToPayload(), draftCase["payload"])

	negDraft := telegram.NewRichMessageDraft("Neg").DraftID(-1)
	if v, ok := negDraft.GetPayloadValue("draft_id"); !ok || v != int64(-1) {
		t.Fatalf("negative draft_id = %v, %v; want -1", v, ok)
	}
	if err := telegram.NewRichMessageDraft().DraftID(0).Err(); !errors.Is(err, telegram.ErrInvalidDraftID) || err.Error() != draftCase["zero_draft_id"].(map[string]any)["message"].(string) {
		t.Fatalf("zero_draft_id err = %v", err)
	}
	if _, err := telegram.NewRichMessageDraft("No ID").To(12345).CheckedDraftPayload(); !errors.Is(err, telegram.ErrMissingDraftID) || err.Error() != draftCase["send_without_draft_id"].(map[string]any)["message"].(string) {
		t.Fatalf("send_without_draft_id err = %v", err)
	}
	// Also ensure Options({"draft_id": 0}) fails closed at send time.
	if _, err := telegram.NewRichMessageDraft("Bad").To(12345).Options(map[string]any{"draft_id": 0}).CheckedDraftPayload(); !errors.Is(err, telegram.ErrInvalidDraftID) {
		t.Fatalf("Options draft_id=0 expected ErrInvalidDraftID, got %v", err)
	}
}
