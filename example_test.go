package telegram_test

import (
	"encoding/json"
	"fmt"

	"github.com/bowerbird-si/laravel-go-telegram"
)

// Example demonstrates building a Telegram message with Markdown formatting
// and styled inline buttons, matching the README quick start.
func Example() {
	message := telegram.NewMessage().
		To(12345).
		ParseMode(telegram.ParseModeMarkdown).
		Line("Hello there!").
		Line("Your invoice has been *PAID*.").
		Line("Thank you!").
		Button("View Invoice", "https://example.com/invoices/42").
		ButtonWithCallback(
			"Download PDF",
			"download_invoice_42",
			telegram.WithButtonColumns(2),
			telegram.WithButtonStyle("primary"),
		)

	raw, err := json.Marshal(message.ToPayload())
	if err != nil {
		panic(err)
	}
	fmt.Println(string(raw))
	// Output: {"text":"Hello there!\nYour invoice has been *PAID*.\nThank you!\n","parse_mode":"Markdown","chat_id":12345,"reply_markup":"{\"inline_keyboard\":[[{\"text\":\"View Invoice\",\"url\":\"https://example.com/invoices/42\"},{\"text\":\"Download PDF\",\"callback_data\":\"download_invoice_42\",\"style\":\"primary\"}]]}"}
}
