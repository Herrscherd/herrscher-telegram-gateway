package telegram

import (
	"errors"
	"testing"

	"github.com/Herrscherd/tgctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func TestASilentRepoListingPostsNothing(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.repoErr = gateway.ErrStaySilent
	chatGateway := startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"), privateText(2, 11, testOwner, "/stop"))
	ctrl.waitFor(t, "the repo listing", func(c *fakeControl) bool { return c.repoCalls == 1 })
	first := decodeCall[tgctl.OutgoingMessage](t, fake.waitCalls(t, "sendMessage", 1)[0])
	if want := chatGateway.msgs.say(stopNoneKey, nil); first.Text != want {
		t.Fatalf("the first message posted is %q, want the /stop answer %q", first.Text, want)
	}
}

func TestASilentCreateAnswersNothing(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.repos = []gateway.RepoRef{{Name: "alpha", Local: true}}
	ctrl.createErr = gateway.ErrStaySilent
	chatGateway := startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"), privateText(2, 11, testOwner, "/stop"))
	ctrl.waitFor(t, "the create", func(c *fakeControl) bool { return len(c.created) == 1 })
	first := decodeCall[tgctl.OutgoingMessage](t, fake.waitCalls(t, "sendMessage", 1)[0])
	if want := chatGateway.msgs.say(stopNoneKey, nil); first.Text != want {
		t.Fatalf("the first message posted is %q, want the /stop answer %q", first.Text, want)
	}
}

func TestAnotherCreateErrorStillPostsItsNotice(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.repos = []gateway.RepoRef{{Name: "alpha", Local: true}}
	ctrl.createErr = contracts.AccessRefused("no")
	startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"), privateText(2, 11, testOwner, "/stop"))
	ctrl.waitFor(t, "the create", func(c *fakeControl) bool { return len(c.created) == 1 })
	if sent := fake.waitCalls(t, "sendMessage", 2); len(sent) != 2 {
		t.Fatalf("%d messages posted, want the refusal notice and the /stop answer", len(sent))
	}
}

func TestASilentResumeNeitherAnswersNorOffersARepo(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.mu.Lock()
	ctrl.sessions = append(ctrl.sessions, contracts.SessionInfo{Name: "tg-42", ChannelID: "42", Gateways: []string{gatewayKind}, Archived: true})
	ctrl.mu.Unlock()
	ctrl.resumeErr = gateway.ErrStaySilent
	ctrl.repos = []gateway.RepoRef{{Name: "alpha", Local: true}, {Name: "beta", Local: true}}
	startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testOwner, "hi"), privateText(2, 11, testOwner, "/stop"))
	ctrl.waitFor(t, "the stop", func(c *fakeControl) bool { return len(c.interrupted) == 1 })
	fake.waitCalls(t, "sendMessage", 1)
	if repoCalls := ctrl.snapshot(func(c *fakeControl) bool { return c.repoCalls == 0 }); !repoCalls {
		t.Fatal("a silent resume offered a repo choice")
	}
	if sent := fake.callsTo("sendMessage"); len(sent) != 1 {
		t.Fatalf("%d messages posted, want only the /stop answer", len(sent))
	}
}

func TestASilentPickAcknowledgesTheButtonWithoutText(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-n100500", "-100500")
	ctrl.dispatchErr = gateway.ErrStaySilent
	chatGateway := startGateway(t, fake, ctrl, map[string]string{chatsSetting: "-100500"})

	conv := contracts.Conversation{Gateway: gatewayKind, ID: "-100500"}
	if err := chatGateway.Menu(t.Context(), conv, "10", "Run the migration?", []contracts.Choice{{Label: "Yes", Value: "allow"}, {Label: "No", Value: "deny"}}); err != nil {
		t.Fatalf("menu: %v", err)
	}
	rows := decodeCall[tgctl.OutgoingMessage](t, fake.waitCalls(t, "sendMessage", 1)[0]).ReplyMarkup.Rows
	pressed := &tgctl.Message{MessageID: 1001, Chat: tgctl.Chat{ID: testGroup, Type: chatTypeSuper}}
	fake.push(pressOn(1, testOwner, pressed, rows[1][0].CallbackData))
	ctrl.waitFor(t, "the pick", func(c *fakeControl) bool { return len(c.dispatches) == 1 })

	answer := decodeCall[tgctl.CallbackAnswer](t, fake.waitCalls(t, "answerCallbackQuery", 1)[0])
	if answer.Text != "" {
		t.Fatalf("a silent pick answered %q", answer.Text)
	}
	if sent := fake.callsTo("sendMessage"); len(sent) != 1 {
		t.Fatalf("%d messages posted, want only the menu", len(sent))
	}
}

func TestAnotherPickErrorStillAnswersWithItsText(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-n100500", "-100500")
	ctrl.dispatchErr = errors.New("refused")
	chatGateway := startGateway(t, fake, ctrl, map[string]string{chatsSetting: "-100500"})

	conv := contracts.Conversation{Gateway: gatewayKind, ID: "-100500"}
	if err := chatGateway.Menu(t.Context(), conv, "10", "Run the migration?", []contracts.Choice{{Label: "Yes", Value: "allow"}, {Label: "No", Value: "deny"}}); err != nil {
		t.Fatalf("menu: %v", err)
	}
	rows := decodeCall[tgctl.OutgoingMessage](t, fake.waitCalls(t, "sendMessage", 1)[0]).ReplyMarkup.Rows
	pressed := &tgctl.Message{MessageID: 1001, Chat: tgctl.Chat{ID: testGroup, Type: chatTypeSuper}}
	fake.push(pressOn(1, testOwner, pressed, rows[1][0].CallbackData))
	ctrl.waitFor(t, "the pick", func(c *fakeControl) bool { return len(c.dispatches) == 1 })

	answer := decodeCall[tgctl.CallbackAnswer](t, fake.waitCalls(t, "answerCallbackQuery", 1)[0])
	if answer.Text == "" {
		t.Fatal("a refused pick was answered without text")
	}
}
