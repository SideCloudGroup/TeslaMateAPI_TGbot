package bot

import (
	"testing"
)

func TestCommandRegistrationScopes(t *testing.T) {
	commands, scopes := commandRegistrationPlan()

	names := map[string]bool{}
	for _, c := range commands {
		names[c.Command] = true
	}
	for _, want := range []string{"start", "help", "cars", "info", "status", "battery", "charge", "drive", "report"} {
		if !names[want] {
			t.Errorf("command %q missing from registration plan", want)
		}
	}

	types := map[string]bool{}
	for _, s := range scopes {
		types[s.Type] = true
	}
	// 2026-12-21 owner 复决：all_chat_administrators 也纳入注册
	for _, want := range []string{"default", "all_private_chats", "all_group_chats", "all_chat_administrators"} {
		if !types[want] {
			t.Errorf("scope %q missing from registration plan", want)
		}
	}
}
