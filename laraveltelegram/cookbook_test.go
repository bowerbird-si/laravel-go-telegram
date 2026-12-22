package laraveltelegram_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"

	"github.com/bowerbird-si/laravel-go-telegram"
	"github.com/bowerbird-si/laravel-go-telegram/laraveltelegram"
	"github.com/bowerbird-si/laravel-go-telegram/telegramtest"
)

type cookbookCustomer struct {
	ID     int64
	ChatID int64
}

func (c *cookbookCustomer) TelegramChatID() laraveltelegram.ChatRoute {
	if c.ChatID == 0 {
		return laraveltelegram.ChatRoute{}
	}
	return laraveltelegram.ChatID(c.ChatID)
}

type cookbookOrderPaid struct {
	OrderID int64
}

func (n cookbookOrderPaid) Messages(_ context.Context, _ *cookbookCustomer) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			telegram.NewMessage().
				ParseMode(telegram.ParseModeMarkdownV2).
				EscapedLine(fmt.Sprintf("Order #%d (paid)!", n.OrderID)).
				Button("View Order", fmt.Sprintf("https://example.com/orders/%d", n.OrderID), telegram.WithButtonStyle("primary")).
				ButtonWithCallback("Receipt PDF", fmt.Sprintf("receipt_%d", n.OrderID)).
				Envelope(),
		},
	}, nil
}

type cookbookDeployAlert struct {
	Release string
}

func (a cookbookDeployAlert) Messages(_ context.Context, _ notification.Routes) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			telegram.NewMessage().
				Bot("alerts").
				Line("Release deployed: " + a.Release).
				DisableNotification().
				Envelope(),
		},
	}, nil
}

// TestCookbookRecipes compiles and executes all recipes documented in docs/cookbook.md.
func TestCookbookRecipes(t *testing.T) {
	t.Parallel()

	var failedCount int
	app := laraveltest.New(t, laravel.Options{
		Packages: []laravel.Package{laraveltelegram.New()},
		Listeners: []laravel.Listener{
			laravel.Listen(func(_ context.Context, e laraveltelegram.NotificationFailed) error {
				failedCount++
				return nil
			}),
		},
	}, laraveltest.Env(map[string]string{
		"TELEGRAM_BOT_TOKEN": syntheticToken,
		"TELEGRAM_BOTS":      "alerts=" + secondaryBotTok,
	}))
	fake := laraveltelegram.Fake(app)

	// Recipe 1: Invoice notification with inline buttons and failure listener.
	cust := &cookbookCustomer{ID: 1, ChatID: 12345}
	if err := notification.Send(app.Context(), cookbookOrderPaid{OrderID: 42}, cust); err != nil {
		t.Fatalf("recipe 1 send: %v", err)
	}
	fake.AssertSentToInt(t, 12345, func(r telegramtest.SentRecord) bool {
		return strings.Contains(r.Text(), `Order \#42 \(paid\)\!`)
	})

	fake.FailChatInt(99999, telegramtest.FailureChatNotFound())
	err := notification.Send(app.Context(), cookbookOrderPaid{OrderID: 43}, &cookbookCustomer{ID: 2, ChatID: 99999})
	if !errors.Is(err, telegram.ErrAPI) || failedCount != 1 {
		t.Fatalf("recipe 1 failure: err=%v failedCount=%d", err, failedCount)
	}

	// Recipe 2: Queued on-demand alert using a named bot.
	if err := notification.Queue(app.Context(), cookbookDeployAlert{Release: "v1.4.0"}, notification.Routes{
		"telegram": laraveltelegram.ChatUsername("@ops_alerts"),
	}); err != nil {
		t.Fatalf("recipe 2 queue: %v", err)
	}
	fake.AssertSentToUsername(t, "@ops_alerts", func(r telegramtest.SentRecord) bool {
		return r.BotName == "alerts" && strings.Contains(r.Text(), "v1.4.0")
	})

	// Recipe 3: PDF upload and mixed media group.
	doc := telegram.NewFile("Monthly invoice attached").
		To(12345).
		FileBytes([]byte("%PDF-1.4"), telegram.FileTypeDocument, "invoice-2026-12.pdf")
	if _, err := laraveltelegram.Send(app.Context(), doc.Envelope()); err != nil {
		t.Fatalf("recipe 3 doc: %v", err)
	}
	album := telegram.NewMediaGroup().
		To(12345).
		Photo("https://example.com/chart.png", telegram.WithCaption("*Summary*")).
		DocumentBytes([]byte("a,b\n1,2\n"), "report.csv", telegram.WithCaption("Raw data"))
	if _, err := laraveltelegram.Send(app.Context(), album.Envelope()); err != nil {
		t.Fatalf("recipe 3 album: %v", err)
	}

	// Recipe 4: Streaming RichMessageDraft and FinalizeDraft.
	draft := telegram.NewRichMessageDraft().To(12345).DraftID(101).CanStop().KeepOnStop()
	var buf strings.Builder
	for _, chunk := range []string{"Hello ", "world!"} {
		buf.WriteString(chunk)
		if _, err := laraveltelegram.Send(app.Context(), draft.Markdown(buf.String()).Envelope()); err != nil {
			t.Fatalf("recipe 4 draft send: %v", err)
		}
	}
	if _, err := laraveltelegram.FinalizeDraft(app.Context(), draft.Markdown(buf.String())); err != nil {
		t.Fatalf("recipe 4 finalize: %v", err)
	}
	fake.AssertSent(t, func(r telegramtest.SentRecord) bool {
		return r.Finalized && r.Method == "sendRichMessage"
	})

	// Recipe 5: Long chunked report with final-chunk button.
	longReport := strings.Repeat("word ", 900)
	chunkMsg := telegram.NewMessage(longReport).
		To(12345).
		Normal().
		Chunk(4096).
		Button("Open Dashboard", "https://example.com/reports")
	res, err := laraveltelegram.Send(app.Context(), chunkMsg.Envelope())
	if err != nil || !res.Chunked || len(res.Responses) < 2 {
		t.Fatalf("recipe 5 chunked: err=%v chunked=%v len=%d", err, res.Chunked, len(res.Responses))
	}

	// Recipe 6: FetchUpdates.
	fake.SetUpdatesResponse(map[string]any{"ok": true, "result": []any{map[string]any{"update_id": 10}}})
	reply, err := laraveltelegram.FetchUpdates(
		app.Context(),
		telegram.NewUpdates().Limit(10).Latest().Options(map[string]any{"timeout": 5}),
	)
	if err != nil || reply["ok"] != true {
		t.Fatalf("recipe 6 updates: err=%v reply=%#v", err, reply)
	}
}
