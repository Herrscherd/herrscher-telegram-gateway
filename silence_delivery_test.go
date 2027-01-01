package telegram

import (
	"testing"

	"github.com/Herrscherd/tgctl"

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
