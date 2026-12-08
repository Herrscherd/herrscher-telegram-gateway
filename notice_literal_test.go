package telegram

import (
	"bytes"
	"errors"
	"strings"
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

func TestRenderFailureShowsTheLocalizedTextAndLogsTheDetail(t *testing.T) {
	var logged bytes.Buffer
	msgs, err := newMessages(i18n.English, bufferLog(&logged))
	if err != nil {
		t.Fatalf("newMessages: %v", err)
	}
	const goError = `template: notice:1:2: executing "notice" at <.Missing>: can't evaluate field Missing`
	got := msgs.renderFailed(i18n.English, contracts.Notice{Code: contracts.CodeSessionNotFound}, errors.New(goError))
	if strings.Contains(got.text, "template:") {
		t.Errorf("the Go error must not reach the chat, got %q", got.text)
	}
	if want := msgs.unexpected(i18n.English, "").text; got.text != want {
		t.Errorf("text = %q, want the localized failure text %q", got.text, want)
	}
	if !strings.Contains(logged.String(), "Missing") {
		t.Errorf("the render error must be logged, got %q", logged.String())
	}
}

func TestAgentEnvRequestReasonReachesTheChatAsLiteralText(t *testing.T) {
	fake := newFakeTelegram(t)
	gateway := startGateway(t, fake, nil, nil)
	const reason = `pour *lire* \ @everyone ` + "`x`" + ` [lien](https://a.test)`
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	notice := contracts.Notice{Code: contracts.CodeSelfToolsEnvRequested, Args: []contracts.Arg{contracts.Text("Key", "API_TOKEN"), contracts.Text("Reason", reason)}}
	if _, err := gateway.Notify(t.Context(), conv, i18n.English, notice); err != nil {
		t.Fatalf("Notify: %v", err)
	}
	sent := decodeCall[tgctl.OutgoingMessage](t, fake.waitCalls(t, "sendMessage", 1)[0])
	if !strings.Contains(sent.Text, reason) {
		t.Errorf("text = %q, want the agent reason verbatim %q", sent.Text, reason)
	}
	if len(sent.Entities) != 0 {
		t.Errorf("the agent reason must not become entities, got %+v", sent.Entities)
	}
}
