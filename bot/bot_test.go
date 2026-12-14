package bot

import (
	"errors"
	"testing"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

func TestCallbackEditMessageID(t *testing.T) {
	photo := &tgbotapi.Message{
		MessageID: 42,
		Caption:   "📊 周报",
		Photo:     []tgbotapi.PhotoSize{{FileID: "file"}},
	}
	if got := callbackEditMessageID(photo); got != 0 {
		t.Fatalf("photo message should send a new menu, got messageID %d", got)
	}
	if canEditMessageText(photo) {
		t.Fatal("photo caption must not be treated as editable text")
	}

	video := &tgbotapi.Message{
		MessageID: 9,
		Caption:   "clip",
		Video:     &tgbotapi.Video{FileID: "vid"},
	}
	if got := callbackEditMessageID(video); got != 0 {
		t.Fatalf("video message should send a new menu, got messageID %d", got)
	}

	text := &tgbotapi.Message{
		MessageID: 7,
		Text:      "请选择要生成的报告周期",
	}
	if got := callbackEditMessageID(text); got != 7 {
		t.Fatalf("text message should keep messageID, got %d", got)
	}
	if !canEditMessageText(text) {
		t.Fatal("text message should be editable in place")
	}

	if got := callbackEditMessageID(nil); got != 0 {
		t.Fatalf("nil message should send a new menu, got %d", got)
	}
}

func TestIsEditMessageTextRejected(t *testing.T) {
	tests := []struct {
		err  error
		want bool
	}{
		{nil, false},
		{errors.New("Bad Request: there is no text in the message to edit"), true},
		{errors.New("Bad Request: message can't be edited"), true},
		{errors.New("Bad Request: message to edit not found"), true},
		{errors.New("Bad Request: message is not modified"), false},
		{errors.New("Bad Request: can't parse entities"), false},
	}
	for _, tt := range tests {
		if got := isEditMessageTextRejected(tt.err); got != tt.want {
			t.Fatalf("isEditMessageTextRejected(%v) = %v, want %v", tt.err, got, tt.want)
		}
	}
}

func TestGetReportResultMenuCallbacks(t *testing.T) {
	menu := GetReportResultMenu("this-week")
	got := map[string]bool{}
	for _, row := range menu.InlineKeyboard {
		for _, btn := range row {
			if btn.CallbackData == nil {
				t.Fatalf("button %q missing callback data", btn.Text)
			}
			got[*btn.CallbackData] = true
		}
	}
	for _, want := range []string{"report_refresh_this-week", "report_menu", "back_main"} {
		if !got[want] {
			t.Fatalf("GetReportResultMenu missing callback %q", want)
		}
	}
}
