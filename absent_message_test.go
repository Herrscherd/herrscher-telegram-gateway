package telegram

import (
	"errors"
	"net/http"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestAnOperatorPostAlreadyDeletedIsWithdrawnAsAbsent(t *testing.T) {
	fake := newFakeTelegram(t)
	chatGateway := startGateway(t, fake, nil, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	posted, err := chatGateway.PostNoticeForOperator(t.Context(), conv, i18n.English, signInNotice("open "+secretLink+" to sign in"))
	if err != nil {
		t.Fatalf("PostForOperator: %v", err)
	}
	fake.mu.Lock()
	fake.deleteGone = true
	fake.mu.Unlock()
	err = chatGateway.WithdrawForOperator(t.Context(), conv, posted)
	if !errors.Is(err, gateway.ErrMessageAbsent) {
		t.Fatalf("WithdrawForOperator = %v, want ErrMessageAbsent for a message already deleted", err)
	}
}

func TestAWithdrawalRefusedByTelegramIsNotAbsent(t *testing.T) {
	fake := newFakeTelegram(t)
	chatGateway := startGateway(t, fake, nil, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	posted, err := chatGateway.PostNoticeForOperator(t.Context(), conv, i18n.English, signInNotice("open "+secretLink+" to sign in"))
	if err != nil {
		t.Fatalf("PostForOperator: %v", err)
	}
	fake.mu.Lock()
	fake.fail["deleteMessage"] = http.StatusForbidden
	fake.mu.Unlock()
	err = chatGateway.WithdrawForOperator(t.Context(), conv, posted)
	if err == nil {
		t.Fatal("WithdrawForOperator = nil, want the refusal of Telegram")
	}
	if errors.Is(err, gateway.ErrMessageAbsent) {
		t.Fatalf("WithdrawForOperator = %v, a refusal must not read as absent", err)
	}
}

func TestAWithdrawalOfAMessageTelegramCannotDeleteIsNotAbsent(t *testing.T) {
	fake := newFakeTelegram(t)
	chatGateway := startGateway(t, fake, nil, nil)
	conv := contracts.Conversation{Gateway: gatewayKind, ID: "42"}
	posted, err := chatGateway.PostNoticeForOperator(t.Context(), conv, i18n.English, signInNotice("open "+secretLink+" to sign in"))
	if err != nil {
		t.Fatalf("PostForOperator: %v", err)
	}
	fake.mu.Lock()
	fake.fail["deleteMessage"] = http.StatusBadRequest
	fake.mu.Unlock()
	err = chatGateway.WithdrawForOperator(t.Context(), conv, posted)
	if err == nil {
		t.Fatal("WithdrawForOperator = nil, want the refusal of Telegram")
	}
	if errors.Is(err, gateway.ErrMessageAbsent) {
		t.Fatalf("WithdrawForOperator = %v, a 400 other than not found must not read as absent", err)
	}
}
