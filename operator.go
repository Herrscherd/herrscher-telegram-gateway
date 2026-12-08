package telegram

import (
	"context"
	"errors"
	"fmt"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/tgctl"
)

const (
	operatorOnlyMark      = "herrscher: for the operator only, never shown to a session\n"
	operatorPartSeparator = ","
)

var _ contracts.OperatorPoster = (*Gateway)(nil)

// PostNoticeForOperator posts notice, rendered in lang, into conv for the
// operator alone. The gateway never reads a message back, nor quotes the
// message a reply answers, so a post reaches no turn by itself; every part also
// starts with a mark, and a forward that carries it is never delivered to a
// session: its sender is told so instead. The id it returns names every part,
// for WithdrawForOperator. It satisfies contracts.OperatorPoster.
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

// WithdrawForOperator deletes every part of a post PostNoticeForOperator made, with
// the bot that sent it. It satisfies contracts.OperatorPoster.
func (g *Gateway) WithdrawForOperator(ctx context.Context, conv contracts.Conversation, msg contracts.MessageID) error {
	ref, err := parseAddress(conv.ID)
	if err != nil {
		return err
	}
	speak := g.voices.speakerAt(ref)
	var failed error
	for raw := range strings.SplitSeq(string(msg), operatorPartSeparator) {
		if raw == "" {
			continue
		}
		partID, parseErr := parseMessageID(raw)
		if parseErr != nil {
			failed = errors.Join(failed, parseErr)
			continue
		}
		if deleteErr := speak.api.DeleteMessage(ctx, ref.chat, partID); deleteErr != nil {
			failed = errors.Join(failed, fmt.Errorf("telegram operator withdraw: %w", deleteErr))
		}
	}
	return failed
}

func forwardsOperatorPost(msg *tgctl.Message) bool {
	text, _ := textOf(msg)
	return msg.ForwardOrigin != nil && strings.Contains(text, strings.TrimSuffix(operatorOnlyMark, "\n"))
}
