package telegram

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestARefusedNoteNeverClearsABindingItDidNotSet(t *testing.T) {
	target := &sink{turn: &turnView{asked: notedPrompt{author: "ana", text: "go"}}, awaitingAck: make(map[uint64]ackOutcome)}
	target.noteUser(t.Context(), notedPrompt{id: 10, author: "ana", text: "go", note: 1})
	target.forgetUser(notedPrompt{id: 10, author: "ana", text: "go", note: 2})
	if target.turn.prompt.id != 10 || target.turn.prompt.note != 1 {
		t.Fatalf("a refusal of another note cleared the binding: prompt %+v", target.turn.prompt)
	}
}

func TestAnAnswerWithABoldAcrossTheLimitKeepsItsMarkersOutOfTheParts(t *testing.T) {
	source := strings.Repeat("a", 30) + " **" + strings.Repeat("b", 40) + "** tail"
	for _, limit := range []int{37, 41, 61} {
		parts := (&sink{}).answer(contracts.Event{Text: source}).split(limit)
		bold := 0
		for _, part := range parts {
			if strings.Contains(part.text, "**") {
				t.Fatalf("limit %d: a marker reached a part: %q", limit, part.text)
			}
			for _, entity := range part.entities {
				if entity.Type == entityBold {
					bold += entity.Length
				}
			}
		}
		if bold != 40 {
			t.Fatalf("limit %d: bold units = %d, want 40", limit, bold)
		}
	}
}
