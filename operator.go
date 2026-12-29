package telegram

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/Herrscherd/tgctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

const (
	operatorOnlyMark      = "herrscher: for the operator only, never shown to a session\n"
	operatorPartSeparator = ","
)

var _ gateway.OperatorPoster = (*Gateway)(nil)

// PostNoticeForOperator posts notice in lang into conv for the operator alone, every part marked so it reaches no session.
func (g *Gateway) PostNoticeForOperator(ctx context.Context, conv contracts.Conversation, lang i18n.Language, notice contracts.Notice) (contracts.MessageID, error) {
	ref, err := parseAddress(conv.ID)
	if err != nil {
		return "", err
	}
	body, err := g.msgs.notice(g.msgs.resolve(lang), notice)
	if err != nil {
		return "", err
	}
	speak := g.voices.speakerAt(ref)
	mark := plain(operatorOnlyMark)
	var sent []string
	for _, part := range body.split(speak.budget() - mark.units()) {
		posted, sendErr := speak.api.SendMessage(ctx, speak.message(ref, 0, part.prepend(mark)))
		if sendErr != nil {
			return contracts.MessageID(strings.Join(sent, operatorPartSeparator)), fmt.Errorf("telegram operator post: %w", sendErr)
		}
		sent = append(sent, formatID(posted.MessageID))
	}
	return contracts.MessageID(strings.Join(sent, operatorPartSeparator)), nil
}

// WithdrawForOperator deletes every part of a post made by PostNoticeForOperator, with the bot that sent it.
func (g *Gateway) WithdrawForOperator(ctx context.Context, conv contracts.Conversation, msg contracts.MessageID) error {
	ref, err := parseAddress(conv.ID)
	if err != nil {
		return err
	}
	speak := g.voices.speakerAt(ref)
	var failed error
	removed, gone := 0, 0
	for raw := range strings.SplitSeq(string(msg), operatorPartSeparator) {
		if raw == "" {
			continue
		}
		partID, parseErr := parseMessageID(raw)
		if parseErr != nil {
			failed = errors.Join(failed, parseErr)
			continue
		}
		switch deleteErr := absentAsGone(speak.api.DeleteMessage(ctx, ref.chat, partID)); {
		case deleteErr == nil:
			removed++
		case errors.Is(deleteErr, gateway.ErrMessageAbsent):
			gone++
		default:
			failed = errors.Join(failed, fmt.Errorf("telegram operator withdraw: %w", deleteErr))
		}
	}
	if failed != nil {
		return failed
	}
	if removed == 0 && gone > 0 {
		return fmt.Errorf("telegram operator withdraw: %w", gateway.ErrMessageAbsent)
	}
	return nil
}

const telegramMessageToDeleteNotFound = "message to delete not found"

func absentAsGone(err error) error {
	failure, ok := errors.AsType[*tgctl.APIError](err)
	if ok && failure.Code == http.StatusBadRequest && strings.Contains(strings.ToLower(failure.Description), telegramMessageToDeleteNotFound) {
		return fmt.Errorf("%w: %w", gateway.ErrMessageAbsent, err)
	}
	return err
}

func forwardsOperatorPost(msg *tgctl.Message) bool {
	text, _ := textOf(msg)
	return msg.ForwardOrigin != nil && strings.Contains(text, strings.TrimSuffix(operatorOnlyMark, "\n"))
}
