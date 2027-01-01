package telegram

import (
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Herrscherd/tgctl"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

var nameMention = regexp.MustCompile(`(?:^|[^A-Za-z0-9_@-])@([A-Za-z0-9_-]+)`)

func voiceNamed(voices []gateway.AgentVoice, agent string) (gateway.AgentVoice, bool) {
	for _, voice := range voices {
		if voice.Agent == agent {
			return voice, true
		}
	}
	return gateway.AgentVoice{}, false
}

type addressTrigger struct {
	present bool
	ignored bool
}

func voiceAnswers(voice gateway.AgentVoice, ignores gateway.BotTriggers, self tgctl.User, msg *tgctl.Message, base chatRef) bool {
	if voice.Paused || voice.Reply == gateway.ReplyNever {
		return false
	}
	return !ignoredBy(voice, ignores, self, msg, base)
}

func ignoredBy(voice gateway.AgentVoice, ignores gateway.BotTriggers, self tgctl.User, msg *tgctl.Message, base chatRef) bool {
	if voice.Reply == gateway.ReplyInChannels && channelHas(voice.Channels, base) {
		return false
	}
	raw, entities := textOf(msg)
	triggers := []addressTrigger{
		{present: msg.Chat.Type == chatTypePrivate, ignored: ignores.Private},
		{present: mentionedBy(raw, entities, self) || namesMentioned(raw, voice.Agent), ignored: ignores.Mentions},
		{present: repliesTo(msg, self), ignored: ignores.Replies},
	}
	found := false
	for _, trigger := range triggers {
		if !trigger.present {
			continue
		}
		found = true
		if !trigger.ignored {
			return false
		}
	}
	return found
}

func repliesTo(msg *tgctl.Message, self tgctl.User) bool {
	return msg.ReplyTo != nil && msg.ReplyTo.From != nil && msg.ReplyTo.From.ID == self.ID
}

func namesPausedVoice(voices []gateway.AgentVoice, text string) bool {
	for _, voice := range voices {
		if voice.Paused && namesMentioned(text, voice.Agent) {
			return true
		}
	}
	return false
}

func channelHas(channels []string, conv chatRef) bool {
	return slices.Contains(channels, conv.String()) || slices.Contains(channels, strconv.FormatInt(conv.chat, 10))
}

func namesMentioned(text, name string) bool {
	for _, hit := range nameMention.FindAllStringSubmatch(text, -1) {
		if strings.EqualFold(hit[1], name) {
			return true
		}
	}
	return false
}

func tokenlessMention(voices []gateway.AgentVoice, bots *voiceBots, msg *tgctl.Message, self tgctl.User, base chatRef) (string, bool) {
	raw, _ := textOf(msg)
	for _, voice := range voices {
		if !validAgent(voice.Agent) || !bots.tokenlessReady(voice.Agent) || !namesMentioned(raw, voice.Agent) {
			continue
		}
		if voiceAnswers(voice, gateway.BotTriggers{}, self, msg, base) {
			return voice.Agent, true
		}
	}
	return "", false
}

func tokenlessChannel(voices []gateway.AgentVoice, bots *voiceBots, msg *tgctl.Message, self tgctl.User, base chatRef) (string, bool) {
	for _, voice := range voices {
		if voice.Reply != gateway.ReplyInChannels || !validAgent(voice.Agent) || !bots.tokenlessReady(voice.Agent) || !channelHas(voice.Channels, base) {
			continue
		}
		if voiceAnswers(voice, gateway.BotTriggers{}, self, msg, base) {
			return voice.Agent, true
		}
	}
	return "", false
}

func capturingAgent(voices []gateway.AgentVoice, bots *voiceBots, msg *tgctl.Message, self tgctl.User, base chatRef) (string, bool) {
	if agent, ok := tokenlessMention(voices, bots, msg, self, base); ok {
		return agent, true
	}
	raw, _ := textOf(msg)
	if namesPausedVoice(voices, raw) {
		return "", false
	}
	return tokenlessChannel(voices, bots, msg, self, base)
}

func pendingHold(voices []gateway.AgentVoice, bots *voiceBots, msg *tgctl.Message, self tgctl.User, base chatRef) (string, bool) {
	raw, _ := textOf(msg)
	for _, voice := range voices {
		if !bots.signingIn(voice.Agent) || !voiceAnswers(voice, gateway.BotTriggers{}, self, msg, base) {
			continue
		}
		if reachesVoice(voice, raw, base) {
			return voice.Agent, true
		}
	}
	return "", false
}

func (r *router) routeOwnVoice(from origin, msg *tgctl.Message, base chatRef, voices []gateway.AgentVoice) []addressee {
	agent := r.voices.agentOf(from)
	voice, ok := voiceNamed(voices, agent)
	if !ok || !voiceAnswers(voice, voice.Ignores, from.self, msg, base) {
		return nil
	}
	conv := address{chatRef: base, agent: agent}
	if text, addressed := addressedTo(from.self, msg); addressed {
		return []addressee{{conv: conv, text: text}}
	}
	if voice.Reply == gateway.ReplyInChannels && channelHas(voice.Channels, base) && !r.namesOtherAddressee(from, msg, voices) {
		return []addressee{{conv: conv, text: plainText(msg)}}
	}
	return nil
}

func (r *router) namesOtherAddressee(from origin, msg *tgctl.Message, voices []gateway.AgentVoice) bool {
	raw, entities := textOf(msg)
	return mentionedBy(raw, entities, r.voices.self) || r.voices.mentionsOtherAgentBot(raw, entities, from.self) || namedTokenless(voices, r.voices, raw)
}

func namedTokenless(voices []gateway.AgentVoice, bots *voiceBots, text string) bool {
	for _, voice := range voices {
		if validAgent(voice.Agent) && !bots.hasOwn(voice.Agent) && namesMentioned(text, voice.Agent) {
			return true
		}
	}
	return false
}

func (r *router) routeHouse(from origin, msg *tgctl.Message, base chatRef, voices []gateway.AgentVoice) []addressee {
	raw, entities := textOf(msg)
	houseMentioned := mentionedBy(raw, entities, from.self)
	if !houseMentioned && r.voices.mentionsAgentBot(raw, entities) {
		return nil
	}
	var targets []addressee
	if agent, ok := capturingAgent(voices, r.voices, msg, from.self, base); ok {
		capture := addressee{conv: address{chatRef: base, agent: agent}, text: textWithoutHouse(msg, from.self)}
		if !houseMentioned {
			return []addressee{capture}
		}
		targets = append(targets, capture)
	}
	if !houseMentioned {
		if agent, held := pendingHold(voices, r.voices, msg, from.self, base); held {
			r.log.Info("message dropped, its agent is still signing in", "agent", agent)
			return nil
		}
	}
	if text, addressed := addressedTo(from.self, msg); addressed {
		targets = append(targets, addressee{conv: address{chatRef: base}, text: text})
	}
	return targets
}
