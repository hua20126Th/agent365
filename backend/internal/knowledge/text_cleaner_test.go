package knowledge

import "testing"

func TestTextCleaner(t *testing.T) {
	cleaner := NewTextCleaner()

	input := "  Agent   365  \r\n\r\n\r\nAI   Platform  "

	got := cleaner.Clean(input)

	want := "Agent 365\n\nAI Platform"

	if got != want {
		t.Fatalf("expected %q, got %q", want, got)
	}
}

func TestTextCleanerMarkdown(t *testing.T) {
	cleaner := NewTextCleaner()

	input := "# Agent 365\n\n- Go Backend\n- AI Agent"

	got := cleaner.Clean(input)

	if got != input {
		t.Fatalf("markdown structure changed: %q", got)
	}
}

func TestTextCleanerEmpty(t *testing.T) {
	cleaner := NewTextCleaner()

	if got := cleaner.Clean(""); got != "" {
		t.Fatalf("expected empty string, got %q", got)
	}
}
