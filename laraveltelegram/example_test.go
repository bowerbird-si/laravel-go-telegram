package laraveltelegram_test

import (
	"context"
	"fmt"
	"log/slog"

	laravel "go.laravel.com"
	"go.laravel.com/notification"

	"github.com/bowerbird-si/laravel-go-telegram"
	"github.com/bowerbird-si/laravel-go-telegram/laraveltelegram"
)

type chatUser struct {
	ID     int64
	ChatID int64
}

func (u *chatUser) TelegramChatID() laraveltelegram.ChatRoute {
	if u.ChatID == 0 {
		return laraveltelegram.ChatRoute{}
	}
	return laraveltelegram.ChatID(u.ChatID)
}

type invoicePaid struct {
	InvoiceID int64
}

func (n invoicePaid) Messages(_ context.Context, _ *chatUser) (notification.Messages, error) {
	return notification.Messages{
		Channels: []any{
			telegram.NewMessage().
				Line("Hello there!").
				Line(fmt.Sprintf("Your invoice #%d has been *PAID*.", n.InvoiceID)).
				Button("View Invoice", fmt.Sprintf("https://example.com/invoices/%d", n.InvoiceID)).
				Envelope(),
		},
	}, nil
}

// Example demonstrates installing laraveltelegram in a Laravel for Go
// application, implementing laraveltelegram.Notifiable, and listening for
// laraveltelegram.NotificationFailed.
func Example() {
	opts := laravel.Options{
		Packages: []laravel.Package{
			laraveltelegram.New(),
		},
		Listeners: []laravel.Listener{
			laravel.Listen(func(ctx context.Context, e laraveltelegram.NotificationFailed) error {
				slog.ErrorContext(ctx, "Telegram notification failed", "chat_id", e.To.String(), "method", e.Method)
				return nil
			}),
		},
	}

	user := &chatUser{ID: 7, ChatID: 12345}
	msgs, _ := (invoicePaid{InvoiceID: 42}).Messages(context.Background(), user)
	fmt.Println(len(opts.Packages), len(msgs.Channels))
	// Output: 1 1
}
