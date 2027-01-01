package telegram

import (
	"context"
	"slices"
	"sync/atomic"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func TestTheAckIsClearedWhenAPromptEndsWithoutATurn(t *testing.T) {
	cases := map[string]struct {
		event contracts.Event
		late  bool
	}{
		"abandoned before the ack":  {event: contracts.Event{Body: contracts.AbandonedEvent{MessageID: "10"}}},
		"reply done before the ack": {event: contracts.Event{Body: contracts.ReplyEvent{Text: "done"}}},
		"abandoned after the ack":   {event: contracts.Event{Body: contracts.AbandonedEvent{MessageID: "10"}}, late: true},
		"reply done after the ack":  {event: contracts.Event{Body: contracts.ReplyEvent{Text: "done"}}, late: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			fake := newFakeTelegram(t)
			ctrl := &emittingControl{fakeControl: newFakeControl()}
			ctrl.live("tg-42", "42")
			chatGateway := startGateway(t, fake, ctrl, nil)
			conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
			ctrl.during = func() {}
			if !tc.late {
				ctrl.during = func() { chatGateway.EmitTo(conv, tc.event) }
			}

			fake.push(privateText(1, 10, testOwner, "go"))
			fake.waitCalls(t, "setMessageReaction", 1)
			if tc.late {
				chatGateway.EmitTo(conv, tc.event)
			}
			settle(t, chatGateway, conv.ID)
			assertAckCleared(t, fake, 10)
		})
	}
}

func assertAckCleared(t *testing.T, fake *fakeTelegram, messageID int64) {
	t.Helper()
	calls := fake.callsTo("setMessageReaction")
	if len(calls) == 0 {
		t.Fatal("no reaction was set on the message")
	}
	last := decodeCall[reactionCall](t, calls[len(calls)-1])
	if last.MessageID != messageID || len(last.Reaction) != 0 {
		t.Fatalf("the last reaction on message %d is %+v, want the ack cleared", messageID, last)
	}
}

type refusingControl struct {
	*fakeControl

	refusing atomic.Bool
}

func (c *refusingControl) Send(ctx context.Context, name string, in gateway.Inbound) error {
	if c.refusing.Load() {
		return gateway.ErrNoSession
	}
	return c.fakeControl.Send(ctx, name, in)
}

func TestARefusedNoteIsWithdrawnAndALaterMessageStillBinds(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := &refusingControl{fakeControl: newFakeControl()}
	ctrl.live("tg-42", "42")
	ctrl.refusing.Store(true)
	chatGateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	target := chatGateway.sinkFor(address{chatRef: chatRef{chat: testOwner}})

	chatGateway.EmitTo(conv, humanAsking(10, "go"))
	settle(t, chatGateway, conv.ID)
	fake.push(privateText(1, 10, testOwner, "go"))
	fake.waitCalls(t, "sendMessage", 1)
	settle(t, chatGateway, conv.ID)
	if len(target.prompts) != 0 || target.turn == nil || target.turn.prompt.id != 0 {
		t.Fatalf("a refused note is still bound: prompts %+v, turn %+v", target.prompts, target.turn)
	}

	ctrl.refusing.Store(false)
	fake.push(privateText(2, 11, testOwner, "go"))
	ctrl.waitFor(t, "the second message", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) == 1 })
	reaction := decodeCall[reactionCall](t, fake.waitCalls(t, "setMessageReaction", 1)[0])
	if reaction.MessageID != 11 || len(reaction.Reaction) != 1 || reaction.Reaction[0].Emoji != ackEmoji {
		t.Fatalf("the accepted message did not bind: reaction %+v", reaction)
	}
}

func TestARefusedMessageNeverGetsTheAckEmoji(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := &refusingControl{fakeControl: newFakeControl()}
	ctrl.live("tg-42", "42")
	ctrl.refusing.Store(true)
	chatGateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}

	chatGateway.EmitTo(conv, humanAsking(10, "go"))
	settle(t, chatGateway, conv.ID)
	fake.push(privateText(1, 10, testOwner, "go"))
	fake.waitCalls(t, "sendMessage", 1)
	settle(t, chatGateway, conv.ID)
	for _, call := range fake.callsTo("setMessageReaction") {
		if reaction := decodeCall[reactionCall](t, call); len(reaction.Reaction) == 1 && reaction.Reaction[0].Emoji == ackEmoji {
			t.Fatalf("a refused message got the ack emoji: %+v", reaction)
		}
	}
}

type emittingControl struct {
	*fakeControl

	during func()
}

func (c *emittingControl) Send(ctx context.Context, name string, in gateway.Inbound) error {
	c.during()
	return c.fakeControl.Send(ctx, name, in)
}

func TestTheAckArrivesWhenTheTurnEndsBeforeTheAcceptedJobRuns(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := &emittingControl{fakeControl: newFakeControl()}
	ctrl.live("tg-42", "42")
	chatGateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	ctrl.during = func() {
		chatGateway.EmitTo(conv, humanAsking(10, "go"))
		chatGateway.EmitTo(conv, contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})
	}

	fake.push(privateText(1, 10, testOwner, "go"))
	calls := fake.waitCalls(t, "setMessageReaction", 2)
	ack := decodeCall[reactionCall](t, calls[0])
	if len(ack.Reaction) != 1 || ack.Reaction[0].Emoji != ackEmoji || ack.MessageID != 10 {
		t.Fatalf("the ack went %+v, want %s on message 10", ack, ackEmoji)
	}
	swap := decodeCall[reactionCall](t, calls[1])
	if len(swap.Reaction) != 0 || swap.MessageID != 10 {
		t.Fatalf("the ack was not cleared after the turn ended: %+v", swap)
	}
}

func TestTheFailureEmojiReplacesTheAckWhenTheTurnFailsBeforeTheAcceptedJobRuns(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := &emittingControl{fakeControl: newFakeControl()}
	ctrl.live("tg-42", "42")
	chatGateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	ctrl.during = func() {
		chatGateway.EmitTo(conv, humanAsking(10, "go"))
		chatGateway.EmitTo(conv, contracts.Event{Body: contracts.ReplyEvent{Text: "done", Outcome: contracts.TurnFailed}})
	}

	fake.push(privateText(1, 10, testOwner, "go"))
	calls := fake.waitCalls(t, "setMessageReaction", 2)
	swap := decodeCall[reactionCall](t, calls[1])
	if len(swap.Reaction) != 1 || swap.Reaction[0].Emoji != failedEmoji || swap.MessageID != 10 {
		t.Fatalf("the outcome after the ack went %+v, want %s on message 10", swap, failedEmoji)
	}
}

func TestTheAckIsClearedWhenTheTurnIsAbandonedBeforeTheAcceptedJobRuns(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := &emittingControl{fakeControl: newFakeControl()}
	ctrl.live("tg-42", "42")
	chatGateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	ctrl.during = func() {
		chatGateway.EmitTo(conv, humanAsking(10, "go"))
		chatGateway.EmitTo(conv, contracts.Event{Body: contracts.AbandonedEvent{MessageID: "10"}})
	}

	fake.push(privateText(1, 10, testOwner, "go"))
	calls := fake.waitCalls(t, "setMessageReaction", 2)
	swap := decodeCall[reactionCall](t, calls[1])
	if len(swap.Reaction) != 0 || swap.MessageID != 10 {
		t.Fatalf("the ack after an abandoned turn was not cleared: %+v", swap)
	}
}

func TestTheTurnAfterAnEarlyDoneGetsItsAck(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	chatGateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}

	fake.push(privateText(1, 10, testOwner, "go"))
	fake.waitCalls(t, "setMessageReaction", 1)
	chatGateway.EmitTo(conv, contracts.Event{Body: contracts.ReplyEvent{Text: "stale"}})
	settle(t, chatGateway, conv.ID)
	chatGateway.EmitTo(conv, humanAsking(10, "go"))
	chatGateway.EmitTo(conv, contracts.Event{Body: contracts.ChunkEvent{Text: "working"}})
	settle(t, chatGateway, conv.ID)

	fake.waitCalls(t, "setMessageReaction", 3)
	var emojis []string
	for _, call := range fake.callsTo("setMessageReaction") {
		got := decodeCall[reactionCall](t, call)
		if got.MessageID != 10 {
			t.Fatalf("a reaction went to message %d, want message 10", got.MessageID)
		}
		emoji := ""
		if len(got.Reaction) == 1 {
			emoji = got.Reaction[0].Emoji
		}
		emojis = append(emojis, emoji)
	}
	if want := []string{ackEmoji, "", ackEmoji}; !slices.Equal(emojis, want) {
		t.Fatalf("message 10 reacts %q, want the ack, its clear, then the ack again %q", emojis, want)
	}
}

func TestTwoHumanEventsWithoutADoneClearTheAckOfTheFirstTurn(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	chatGateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}

	fake.push(privateText(1, 10, testOwner, "first"))
	fake.push(privateText(2, 11, testOwner, "second"))
	fake.waitCalls(t, "setMessageReaction", 2)
	settle(t, chatGateway, conv.ID)
	chatGateway.EmitTo(conv, humanAsking(10, "first"))
	chatGateway.EmitTo(conv, humanAsking(11, "second"))
	chatGateway.EmitTo(conv, contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})
	settle(t, chatGateway, conv.ID)

	for _, messageID := range []int64{10, 11} {
		if got := lastReactionOn(t, fake, messageID); len(got.Reaction) != 0 {
			t.Fatalf("message %d keeps %+v after its turns ended, want the ack cleared", messageID, got)
		}
	}
}

func lastReactionOn(t *testing.T, fake *fakeTelegram, messageID int64) reactionCall {
	t.Helper()
	calls := fake.callsTo("setMessageReaction")
	for index := len(calls) - 1; index >= 0; index-- {
		if got := decodeCall[reactionCall](t, calls[index]); got.MessageID == messageID {
			return got
		}
	}
	t.Fatalf("no reaction was set on message %d", messageID)
	return reactionCall{}
}
