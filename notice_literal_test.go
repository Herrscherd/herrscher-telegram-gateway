package telegram

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/tgctl"
)

func TestNoticeArgumentsReachTheChatAsLiteralText(t *testing.T) {
	fake := newFakeTelegram(t)
	gateway := startGateway(t, fake, nil, nil)
	const name = `*bold* _it_ \ @everyone ` + "`code`" + ` ~~gone~~ [link](https://a.test)`
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	notice := contracts.Notice{Code: contracts.CodeSessionNotFound, Args: []contracts.Arg{contracts.Text("Name", name)}}
	if _, err := gateway.Notify(t.Context(), conv, i18n.English, notice); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	sent := decodeCall[tgctl.OutgoingMessage](t, fake.waitCalls(t, "sendMessage", 1)[0])
	if want := "no session named " + name; sent.Text != want {
		t.Errorf("text = %q, want the argument verbatim %q", sent.Text, want)
	}
	if len(sent.Entities) != 0 {
		t.Errorf("the argument must not become entities, got %+v", sent.Entities)
	}
}
