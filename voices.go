package telegram

import (
	"errors"
	"fmt"
	"sync"

	"github.com/Herrscherd/tgctl"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

var (
	errBotNameTaken = errors.New("another live bot already has this name")
	errBadBotName   = errors.New("the new name is not a valid bot name")
)

type agentSlot struct {
	name string
}

type origin struct {
	slot *agentSlot
	api  bot
	self tgctl.User
}

func (o origin) house() bool { return o.slot == nil }

type ownBot struct {
	client bot
	self   tgctl.User
	slot   *agentSlot
}

type voiceBots struct {
	house bot
	self  tgctl.User

	mu      sync.Mutex
	own     map[string]ownBot
	signing map[string]*agentSlot
}

func newVoiceBots(house bot, self tgctl.User) *voiceBots {
	return &voiceBots{house: house, self: self, own: make(map[string]ownBot), signing: make(map[string]*agentSlot)}
}

func (b *voiceBots) expect(agent string) *agentSlot {
	b.mu.Lock()
	defer b.mu.Unlock()
	slot := &agentSlot{name: agent}
	b.signing[agent] = slot
	return slot
}

func (b *voiceBots) nameOf(slot *agentSlot) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slot.name
}

func (b *voiceBots) agentOf(from origin) string {
	if from.house() {
		return ""
	}
	return b.nameOf(from.slot)
}

func (b *voiceBots) admit(slot *agentSlot, client bot, self tgctl.User) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.settleLocked(slot.name)
	if b.ownsLocked(self.ID) {
		return false
	}
	b.own[slot.name] = ownBot{client: client, self: self, slot: slot}
	return true
}

func (b *voiceBots) refuse(slot *agentSlot) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.settleLocked(slot.name)
}

func (b *voiceBots) settleLocked(agent string) {
	delete(b.signing, agent)
}

func (b *voiceBots) rename(agent, next string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	slot, ok := b.slotLocked(agent)
	if !ok {
		return gateway.ErrNoOwnBot
	}
	if next == agent {
		return nil
	}
	if !validAgent(next) {
		return fmt.Errorf("%w: %q", errBadBotName, next)
	}
	if b.heldLocked(next) {
		return fmt.Errorf("%w: %q", errBotNameTaken, next)
	}
	b.moveLocked(agent, next)
	slot.name = next
	return nil
}

func (b *voiceBots) slotLocked(agent string) (*agentSlot, bool) {
	if ready, ok := b.own[agent]; ok {
		return ready.slot, true
	}
	slot, pending := b.signing[agent]
	return slot, pending
}

func (b *voiceBots) heldLocked(agent string) bool {
	_, ready := b.own[agent]
	_, pending := b.signing[agent]
	return ready || pending
}

func (b *voiceBots) moveLocked(agent, next string) {
	if ready, ok := b.own[agent]; ok {
		delete(b.own, agent)
		b.own[next] = ready
	}
	if slot, ok := b.signing[agent]; ok {
		delete(b.signing, agent)
		b.signing[next] = slot
	}
}

func (b *voiceBots) ownsLocked(botID int64) bool {
	if botID == b.self.ID {
		return true
	}
	for _, bot := range b.own {
		if bot.self.ID == botID {
			return true
		}
	}
	return false
}

func (b *voiceBots) tokenlessReady(agent string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, own := b.own[agent]
	_, signing := b.signing[agent]
	return !own && !signing
}

func (b *voiceBots) signingIn(agent string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	_, pending := b.signing[agent]
	return pending
}

func (b *voiceBots) ownOf(agent string) (ownBot, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	bot, ok := b.own[agent]
	return bot, ok
}

func (b *voiceBots) hasOwn(agent string) bool {
	_, ok := b.ownOf(agent)
	return ok
}

func (b *voiceBots) identities() []tgctl.User {
	b.mu.Lock()
	defer b.mu.Unlock()
	ids := make([]tgctl.User, 0, len(b.own))
	for _, bot := range b.own {
		ids = append(ids, bot.self)
	}
	return ids
}

func (b *voiceBots) authoredByOwn(msg *tgctl.Message) bool {
	if msg.From == nil || msg.From.ID == 0 {
		return false
	}
	if msg.From.ID == b.self.ID {
		return true
	}
	for _, id := range b.identities() {
		if id.ID == msg.From.ID {
			return true
		}
	}
	return false
}

func (b *voiceBots) mentionsAgentBot(raw string, entities []tgctl.Entity) bool {
	return mentionedByAny(raw, entities, b.identities())
}

func (b *voiceBots) mentionsOtherAgentBot(raw string, entities []tgctl.Entity, self tgctl.User) bool {
	var others []tgctl.User
	for _, identity := range b.identities() {
		if identity.ID != self.ID {
			others = append(others, identity)
		}
	}
	return mentionedByAny(raw, entities, others)
}

func mentionedByAny(raw string, entities []tgctl.Entity, ids []tgctl.User) bool {
	for _, id := range ids {
		if mentionedBy(raw, entities, id) {
			return true
		}
	}
	return false
}

func (b *voiceBots) speakerAt(conv address) speaker {
	if own, ok := b.ownOf(conv.agent); ok {
		return speaker{api: own.client}
	}
	return speaker{api: b.house, header: agentHeader(conv.agent)}
}

func (b *voiceBots) menuSpeakerAt(conv address) speaker {
	return speaker{api: b.house, header: agentHeader(conv.agent)}
}

type speaker struct {
	api    bot
	header formatted
}

func (s speaker) budget() int { return messageMaxUnits - s.header.units() }

func (s speaker) frame(part formatted) formatted {
	return part.prepend(s.header)
}

func (s speaker) message(conv address, replyTo int64, part formatted) tgctl.OutgoingMessage {
	framed := s.frame(part)
	out := tgctl.OutgoingMessage{ChatID: conv.chat, ThreadID: conv.thread, Text: framed.text, Entities: framed.entities, LinkPreview: noPreview()}
	if replyTo != 0 {
		out.ReplyParameters = &tgctl.ReplyParameters{MessageID: replyTo, AllowSendingWithoutReply: true}
	}
	return out
}

func agentHeader(agent string) formatted {
	if agent == "" {
		return formatted{}
	}
	var out formatter
	out.span(entityBold, agent, tgctl.Entity{})
	out.write("\n")
	return out.result()
}
