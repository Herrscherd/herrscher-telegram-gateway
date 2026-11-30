package telegram

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/tgctl"
)

const secretLink = "http://127.0.0.1:53682/auth?state=SECRETSTATE"

func postForOperator(t *testing.T, gateway *Gateway, fake *fakeTelegram) tgctl.Message {
	t.Helper()
	_, err := gateway.PostForOperator(t.Context(), contracts.Conversation{Gateway: gatewayKind, ID: "42"}, "open "+secretLink+" to sign in")
	if err != nil {
		t.Fatalf("PostForOperator: %v", err)
	}
	sent := fake.callsTo("sendMessage")
	if len(sent) != 1 {
		t.Fatalf("sent %d messages, want one", len(sent))
	}
	out := decodeCall[tgctl.OutgoingMessage](t, sent[0])
	if !strings.Contains(out.Text, secretLink) {
		t.Fatalf("posted %q, want the link", out.Text)
	}
	return tgctl.Message{MessageID: 1, From: &tgctl.User{ID: testBotID, IsBot: true, Username: testBotName}, Chat: tgctl.Chat{ID: testOwner, Type: chatTypePrivate}, Text: out.Text}
}

func TestAReplyToAnOperatorPostCarriesOnlyWhatTheOperatorWrote(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	gateway := startGateway(t, fake, ctrl, nil)
	posted := postForOperator(t, gateway, fake)

	reply := privateText(1, 10, testOwner, "done")
	reply.Message.ReplyTo = &posted
	fake.push(reply)

	ctrl.waitFor(t, "the reply", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) == 1 })
	if got := ctrl.submitted["tg-42"][0].Text; got != "done" {
		t.Fatalf("turn = %q, want only what the operator wrote", got)
	}
}

func TestAForwardedOperatorPostNeverReachesASession(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	gateway := startGateway(t, fake, ctrl, nil)
	posted := postForOperator(t, gateway, fake)

	fake.push(privateText(1, 10, testOwner, posted.Text), privateText(2, 11, testOwner, "after"))

	ctrl.waitFor(t, "the next message", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) > 0 })
	for _, in := range ctrl.submitted["tg-42"] {
		if strings.Contains(in.Text, "SECRETSTATE") {
			t.Fatalf("a forward of the operator post reached the session: %q", in.Text)
		}
	}
	if got := ctrl.submitted["tg-42"]; len(got) != 1 || got[0].Text != "after" {
		t.Fatalf("session got %+v, want only the message after the forward", got)
	}
}

func TestAnOperatorPostIsWithdrawnPartByPart(t *testing.T) {
	fake := newFakeTelegram(t)
	gateway := startGateway(t, fake, nil, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	posted, err := gateway.PostForOperator(t.Context(), conv, strings.Repeat("x ", messageMaxUnits))
	if err != nil {
		t.Fatalf("PostForOperator: %v", err)
	}
	sent := fake.callsTo("sendMessage")
	for _, call := range sent {
		if out := decodeCall[tgctl.OutgoingMessage](t, call); !strings.HasPrefix(out.Text, operatorOnlyMark) {
			t.Fatalf("a part was posted without the operator mark: %q", out.Text[:40])
		}
	}
	if err := gateway.WithdrawForOperator(t.Context(), conv, posted); err != nil {
		t.Fatalf("WithdrawForOperator: %v", err)
	}
	deleted := fake.callsTo("deleteMessage")
	if len(sent) < 2 || len(deleted) != len(sent) {
		t.Fatalf("sent %d parts, deleted %d, want every part deleted", len(sent), len(deleted))
	}
}
