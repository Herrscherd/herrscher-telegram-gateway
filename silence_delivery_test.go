package telegram

import (
	"testing"

	"github.com/Herrscherd/tgctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func TestAMessageTheHostLeavesUnansweredInAnOpenSessionAsksNoProjectAndPostsNothing(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.repos = []gateway.RepoRef{{Name: "alpha", Local: true}, {Name: "beta", Local: true}}
	ctrl.live("tg-42", "42")
	ctrl.sendErr = gateway.ErrStaySilent
	chatGateway := startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"), privateText(2, 11, testOwner, "/stop"))
	ctrl.waitFor(t, "the stop", func(c *fakeControl) bool { return len(c.interrupted) == 1 })
	first := decodeCall[tgctl.OutgoingMessage](t, fake.waitCalls(t, "sendMessage", 1)[0])
	if want := chatGateway.msgs.say(stopSentKey, nil); first.Text != want {
		t.Fatalf("the first message posted is %q, want the /stop answer %q", first.Text, want)
	}
	if repoCalls := ctrl.snapshot(func(c *fakeControl) bool { return c.repoCalls == 0 }); !repoCalls {
		t.Fatal("a message left unanswered by the host offered a project choice")
	}
}

func archivedSession(ctrl *fakeControl, name, conv string) {
	ctrl.mu.Lock()
	defer ctrl.mu.Unlock()
	ctrl.sessions = append(ctrl.sessions, contracts.SessionInfo{Name: name, ChannelID: conv, Gateways: []string{gatewayKind}, Archived: true})
}

func TestAnArchivedSessionIsNotWokenByAMessageTheHostLeavesUnanswered(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	archivedSession(ctrl, "tg-42", "42")
	ctrl.sendErr = gateway.ErrStaySilent
	startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"), privateText(2, 11, testOwner, "/stop"))
	ctrl.waitFor(t, "the stop", func(c *fakeControl) bool { return len(c.interrupted) == 1 })
	if resumed := ctrl.snapshot(func(c *fakeControl) bool { return len(c.resumed) == 0 }); !resumed {
		t.Fatalf("a message left unanswered woke the archived session: resumed %v", ctrl.resumed)
	}
	fake.waitCalls(t, "sendMessage", 1)
}

func TestAnArchivedSessionIsWokenOnceWhenTheCoreSaysNoSession(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	archivedSession(ctrl, "tg-42", "42")
	startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"))
	ctrl.waitFor(t, "the delivery", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) == 1 })
	if resumed := ctrl.snapshot(func(c *fakeControl) bool { return len(c.resumed) == 1 }); !resumed {
		t.Fatalf("resumed %v, want the archived session woken once", ctrl.resumed)
	}
}

func TestARefusedMessageIsSaidOnceAndOffersNoProject(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.repos = []gateway.RepoRef{{Name: "alpha", Local: true}, {Name: "beta", Local: true}}
	ctrl.live("tg-42", "42")
	ctrl.sendErr = contracts.AccessRefused("no")
	chatGateway := startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"), privateText(2, 11, testOwner, "/stop"))
	ctrl.waitFor(t, "the stop", func(c *fakeControl) bool { return len(c.interrupted) == 1 })
	sent := fake.waitCalls(t, "sendMessage", 2)
	if last := decodeCall[tgctl.OutgoingMessage](t, sent[1]); last.Text != chatGateway.msgs.say(stopSentKey, nil) {
		t.Fatalf("second message posted is %q, want the /stop answer", last.Text)
	}
	if repoCalls := ctrl.snapshot(func(c *fakeControl) bool { return c.repoCalls == 0 }); !repoCalls {
		t.Fatal("a refused message offered a project choice")
	}
}

func TestTheAuthorIsTheIdentityGivenToSend(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"))
	ctrl.waitFor(t, "the delivery", func(c *fakeControl) bool { return len(c.sentBy) == 1 })
	if sentBy := ctrl.snapshot(func(c *fakeControl) bool { return c.sentBy[0] == principalOf(testOwner) }); !sentBy {
		t.Fatalf("sentBy %v, want the author %q", ctrl.sentBy, principalOf(testOwner))
	}
}

func TestTheAuthorIsTheIdentityGivenToCreate(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.repos = []gateway.RepoRef{{Name: "alpha", Local: true}}
	startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"))
	ctrl.waitFor(t, "the create", func(c *fakeControl) bool { return len(c.createdBy) == 1 })
	if createdBy := ctrl.snapshot(func(c *fakeControl) bool { return c.createdBy[0] == principalOf(testOwner) }); !createdBy {
		t.Fatalf("createdBy %v, want the author %q", ctrl.createdBy, principalOf(testOwner))
	}
}

func TestAMenuPickCreatesTheSessionAsItsWriter(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.repos = []gateway.RepoRef{{Name: "alpha", Local: true}, {Name: "beta", Local: true}}
	startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"))
	rows := decodeCall[tgctl.OutgoingMessage](t, fake.waitCalls(t, "sendMessage", 1)[0]).ReplyMarkup.Rows
	pressed := &tgctl.Message{MessageID: 1001, Chat: tgctl.Chat{ID: testOwner, Type: chatTypePrivate}}
	fake.push(pressOn(2, testOwner, pressed, rows[0][0].CallbackData))
	ctrl.waitFor(t, "the create", func(c *fakeControl) bool { return len(c.createdBy) == 1 })
	if createdBy := ctrl.snapshot(func(c *fakeControl) bool { return c.createdBy[0] == principalOf(testOwner) }); !createdBy {
		t.Fatalf("createdBy %v, want the writer %q", ctrl.createdBy, principalOf(testOwner))
	}
}
