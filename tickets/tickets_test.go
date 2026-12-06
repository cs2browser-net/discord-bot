package tickets

import (
	"strings"
	"testing"

	"github.com/bwmarrin/discordgo"
)

func TestSanitize(t *testing.T) {
	for in, want := range map[string]string{
		"ticket-John.Doe!!": "ticket-john-doe-",
		"ticket-a__b--c":    "ticket-a__b-c",
		"ticket-Ünïcode":    "ticket-n-code",
	} {
		if got := sanitize(in); got != want {
			t.Errorf("sanitize(%q) = %q, want %q", in, got, want)
		}
	}
	if got := sanitize("ticket-" + strings.Repeat("x", 200)); len(got) != 90 {
		t.Errorf("sanitize did not cap length: %d", len(got))
	}
}

func TestUniqueName(t *testing.T) {
	existing := []*discordgo.Channel{{Name: "ticket-bob"}, {Name: "ticket-bob-2"}}
	if got := uniqueName("ticket-bob", existing); got != "ticket-bob-3" {
		t.Errorf("got %q", got)
	}
	if got := uniqueName("ticket-amy", existing); got != "ticket-amy" {
		t.Errorf("got %q", got)
	}
}

func TestOpener(t *testing.T) {
	if got := opener("ticket_opener:123456789012345678"); got != "123456789012345678" {
		t.Errorf("got %q", got)
	}
	if got := opener("no opener here"); got != "" {
		t.Errorf("got %q", got)
	}
}
