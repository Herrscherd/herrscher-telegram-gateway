package telegram

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/tgctl"
)

func humanWithID(messageID int64, text string) contracts.Event {
	return contracts.Event{Body: contracts.HumanEvent{Who: "ana", Text: text, MessageID: formatID(messageID)}}
}

func abandonedWithID(messageID int64) contracts.Event {
	return contracts.Event{Body: contracts.AbandonedEvent{MessageID: formatID(messageID)}}
}

func TestIdenticalMessagesFromOneAuthorDoNotGetConfused(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	gateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}

	fake.push(privateText(1, 10, testOwner, "go"), privateText(2, 11, testOwner, "go"))
	ctrl.waitFor(t, "both copies", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) == 2 })
	fake.waitCalls(t, "setMessageReaction", 2)
	settle(t, gateway, conv.ID)

	gateway.EmitTo(conv, humanWithID(11, "go"))
	gateway.EmitTo(conv, contracts.Event{Body: contracts.ReplyEvent{Text: "done"}})
	settle(t, gateway, conv.ID)

	answer := decodeCall[tgctl.OutgoingMessage](t, fake.waitCalls(t, "sendMessage", 1)[0])
	if answer.ReplyParameters == nil || answer.ReplyParameters.MessageID != 11 {
		t.Fatalf("the answer replies to %+v, want 11", answer.ReplyParameters)
	}
	if got := lastReactionOn(t, fake, 11); len(got.Reaction) != 0 {
		t.Fatalf("message 11 keeps %+v after its turn ended", got)
	}
}

func TestReplyAttachesToTheMessageAfterTheQueueChanged(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	gateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}

	fake.push(privateText(1, 10, testOwner, "first"), privateText(2, 11, testOwner, "second"), privateText(3, 12, testOwner, "second"))
	ctrl.waitFor(t, "the queue", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) == 3 })
	fake.waitCalls(t, "setMessageReaction", 3)
	settle(t, gateway, conv.ID)

	gateway.EmitTo(conv, humanWithID(10, "first"))
	gateway.EmitTo(conv, contracts.Event{Body: contracts.ReplyEvent{Text: "one"}})
	settle(t, gateway, conv.ID)
	gateway.EmitTo(conv, humanWithID(12, "second"))
	gateway.EmitTo(conv, contracts.Event{Body: contracts.ReplyEvent{Text: "two"}})
	settle(t, gateway, conv.ID)

	sent := fake.waitCalls(t, "sendMessage", 2)
	for index, want := range []int64{10, 12} {
		answer := decodeCall[tgctl.OutgoingMessage](t, sent[index])
		if answer.ReplyParameters == nil || answer.ReplyParameters.MessageID != want {
			t.Fatalf("answer %d = %+v, want a reply to %d", index, answer.ReplyParameters, want)
		}
	}
	if got := lastReactionOn(t, fake, 12); len(got.Reaction) != 0 {
		t.Fatalf("message 12 keeps %+v after its turn ended", got)
	}
}

func TestAbandonRemovesTheAckOfTheRightMessage(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	gateway := startGateway(t, fake, ctrl, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}

	fake.push(privateText(1, 10, testOwner, "first"), privateText(2, 11, testOwner, "second"))
	ctrl.waitFor(t, "both messages", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) == 2 })
	fake.waitCalls(t, "setMessageReaction", 2)
	settle(t, gateway, conv.ID)

	gateway.EmitTo(conv, abandonedWithID(11))
	settle(t, gateway, conv.ID)

	if got := lastReactionOn(t, fake, 11); len(got.Reaction) != 0 {
		t.Fatalf("message 11 keeps %+v after its abandon", got)
	}
	if got := lastReactionOn(t, fake, 10); len(got.Reaction) != 1 || got.Reaction[0].Emoji != ackEmoji {
		t.Fatalf("message 10 lost its ack: %+v", got)
	}
}
