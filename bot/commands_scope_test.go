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
	for _, want := range []string{"default", "all_private_chats", "all_group_chats"} {
		if !types[want] {
			t.Errorf("scope %q missing from registration plan", want)
		}
	}
	if types["all_chat_administrators"] {
		t.Error("all_chat_administrators should NOT be registered per user decision")
	}
}
