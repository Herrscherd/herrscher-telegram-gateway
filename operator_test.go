package telegram

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/tgctl"
)

const secretLink = "http://127.0.0.1:53682/auth?state=SECRETSTATE"

func signInNotice(note string) contracts.Notice {
	return contracts.Notice{Code: contracts.CodeConnectorSignIn, Args: []contracts.Arg{
		contracts.Text("Family", "mail"),
		contracts.Text("Instance", "box"),
		contracts.Text("Kind", "typed"),
		contracts.Text("Link", secretLink),
		contracts.Text("Note", note),
	}}
}

func postForOperator(t *testing.T, gateway *Gateway, fake *fakeTelegram) tgctl.Message {
	t.Helper()
	_, err := gateway.PostNoticeForOperator(t.Context(), contracts.Conversation{Gateway: gatewayKind, ID: "42"}, i18n.English, signInNotice("to sign in"))
	if err != nil {
		t.Fatalf("PostNoticeForOperator: %v", err)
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

func TestAForwardedOperatorPostNeverReachesASessionAndItsSenderIsTold(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	gateway := startGateway(t, fake, ctrl, nil)
	posted := postForOperator(t, gateway, fake)

	forward := privateText(1, 10, testOwner, posted.Text)
	forward.Message.ForwardOrigin = &tgctl.Origin{Type: "user", Date: 1700000000}
	fake.push(forward, privateText(2, 11, testOwner, "after"))

	ctrl.waitFor(t, "the next message", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) > 0 })
	if got := ctrl.submitted["tg-42"]; len(got) != 1 || got[0].Text != "after" {
		t.Fatalf("session got %+v, want only the message after the forward", got)
	}
	told := false
	for _, call := range fake.callsTo("sendMessage")[1:] {
		out := decodeCall[tgctl.OutgoingMessage](t, call)
		if strings.Contains(out.Text, "SECRETSTATE") {
			t.Fatalf("the refusal repeated the link: %q", out.Text)
		}
		told = told || (out.ChatID == testOwner && strings.Contains(out.Text, "not delivered"))
	}
	if !told {
		t.Fatal("the sender of the forward was not told it was not delivered")
	}
}

func TestATypedMessageQuotingTheMarkStillReachesTheSession(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	startGateway(t, fake, ctrl, nil)

	typed := "why does it say " + strings.TrimSuffix(operatorOnlyMark, "\n") + "?"
	fake.push(privateText(1, 10, testOwner, typed))

	ctrl.waitFor(t, "the typed message", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) == 1 })
	if got := ctrl.submitted["tg-42"][0].Text; got != typed {
		t.Fatalf("turn = %q, want the typed message as it is", got)
	}
}

func TestAnOperatorPostIsWithdrawnPartByPart(t *testing.T) {
	fake := newFakeTelegram(t)
	gateway := startGateway(t, fake, nil, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	posted, err := gateway.PostNoticeForOperator(t.Context(), conv, i18n.English, signInNotice(strings.Repeat("x ", messageMaxUnits)))
	if err != nil {
		t.Fatalf("PostNoticeForOperator: %v", err)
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
