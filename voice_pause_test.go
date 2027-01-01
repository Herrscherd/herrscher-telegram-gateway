package telegram

import (
	"testing"

	"github.com/Herrscherd/tgctl"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func replyToOwnBot(text string, entities ...tgctl.Entity) tgctl.Message {
	msg := groupText(text, entities...)
	msg.ReplyTo = &tgctl.Message{MessageID: 5, From: &tgctl.User{ID: voiceBotID, IsBot: true}}
	return msg
}

func privateToOwnBot(text string) tgctl.Message {
	return tgctl.Message{
		MessageID: 10, Chat: tgctl.Chat{ID: testOwner, Type: chatTypePrivate},
		From: &tgctl.User{ID: testOwner, FirstName: "Ana"}, Text: text,
	}
}

func TestAPausedVoiceAnswersNothingThroughItsOwnBot(t *testing.T) {
	router, voices, from := voiceRouterFixture(t)
	voices[0].Paused = true
	cases := map[string]tgctl.Message{
		"plain message of its chat":    groupText("a plain message"),
		"explicit mention of its bot":  groupText("@"+voiceBotName+" take this", mentionOf(voiceBotName)),
		"private message to its bot":   privateToOwnBot("hello"),
		"reply to one of its messages": replyToOwnBot("and this"),
	}
	for name, msg := range cases {
		t.Run(name, func(t *testing.T) {
			if targets := router.route(from, &msg, voices); len(targets) != 0 {
				t.Fatalf("paused ana answered %q: %+v", msg.Text, targets)
			}
		})
	}
}

func TestAVoiceAnswersAgainOnceItsPauseIsLifted(t *testing.T) {
	router, voices, from := voiceRouterFixture(t)
	msg := groupText("a plain message")
	voices[0].Paused = true
	if targets := router.route(from, &msg, voices); len(targets) != 0 {
		t.Fatalf("paused ana answered: %+v", targets)
	}
	voices[0].Paused = false
	if targets := router.route(from, &msg, voices); len(targets) != 1 {
		t.Fatalf("resumed ana route = %+v, want one target", targets)
	}
}

func TestAPausedTokenlessVoiceIsNotCapturedThroughTheHouse(t *testing.T) {
	cases := map[string]struct {
		reply gateway.ReplyRule
		text  string
	}{
		"named through the house":       {reply: gateway.ReplyOnMention, text: "@bob take this"},
		"its channel through the house": {reply: gateway.ReplyInChannels, text: "a plain message"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			router, house := houseRouter()
			voices := []gateway.AgentVoice{voiceOf(t, "bob", "", tc.reply, "-100500")}
			voices[0].Paused = true
			msg := groupText(tc.text)
			if targets := router.route(house, &msg, voices); len(targets) != 0 {
				t.Fatalf("paused bob captured %q: %+v", tc.text, targets)
			}
		})
	}
}

func TestAMessageNamingAPausedVoiceIsNotGivenToAnotherVoice(t *testing.T) {
	router, house := houseRouter()
	paused := voiceOf(t, "bob", "", gateway.ReplyOnMention)
	paused.Paused = true
	voices := []gateway.AgentVoice{paused, voiceOf(t, "carol", "", gateway.ReplyInChannels, "-100500")}
	msg := groupText("@bob take this")

	if targets := router.route(house, &msg, voices); len(targets) != 0 {
		t.Fatalf("carol took a message naming paused bob: %+v", targets)
	}
}

func TestAPausedVoiceHoldsNothingWhileItSignsIn(t *testing.T) {
	router, house := houseRouter()
	router.voices.expect("bob")
	paused := voiceOf(t, "bob", "", gateway.ReplyOnMention)
	paused.Paused = true
	msg := groupText("@bob hi")

	if agent, held := pendingHold([]gateway.AgentVoice{paused}, router.voices, &msg, house.self, chatRef{chat: testGroup}); held {
		t.Fatalf("paused %s held a message while signing in", agent)
	}
}

func TestAnIgnoredTriggerAloneLeavesItsMessageUnanswered(t *testing.T) {
	cases := map[string]struct {
		ignores gateway.BotTriggers
		msg     tgctl.Message
	}{
		"private chat ignored":      {ignores: gateway.BotTriggers{Private: true}, msg: privateToOwnBot("hello")},
		"mention ignored":           {ignores: gateway.BotTriggers{Mentions: true}, msg: groupText("@"+voiceBotName+" take this", mentionOf(voiceBotName))},
		"name alone ignored":        {ignores: gateway.BotTriggers{Mentions: true}, msg: groupText("ana take this")},
		"reply ignored":             {ignores: gateway.BotTriggers{Replies: true}, msg: replyToOwnBot("and this")},
		"mention and reply ignored": {ignores: gateway.BotTriggers{Mentions: true, Replies: true}, msg: replyToOwnBot("@"+voiceBotName+" and this", mentionOf(voiceBotName))},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			router, voices, from := voiceRouterFixture(t)
			voices[0] = voiceOf(t, "ana", voiceToken, gateway.ReplyOnMention)
			voices[0].Ignores = tc.ignores
			if targets := router.route(from, &tc.msg, voices); len(targets) != 0 {
				t.Fatalf("ana answered %q although its triggers are ignored: %+v", tc.msg.Text, targets)
			}
		})
	}
}

func TestAnAcceptedTriggerAnswersEvenWhenAnotherIsIgnored(t *testing.T) {
	router, voices, from := voiceRouterFixture(t)
	voices[0] = voiceOf(t, "ana", voiceToken, gateway.ReplyOnMention)
	voices[0].Ignores = gateway.BotTriggers{Mentions: true}
	msg := replyToOwnBot("@"+voiceBotName+" and this", mentionOf(voiceBotName))

	if targets := router.route(from, &msg, voices); len(targets) != 1 {
		t.Fatalf("route = %+v, want ana to answer the reply alone", targets)
	}
}

func TestAChannelAttributedVoiceAnswersDespiteItsIgnores(t *testing.T) {
	router, voices, from := voiceRouterFixture(t)
	voices[0].Ignores = gateway.BotTriggers{Mentions: true, Private: true}
	msg := groupText("@"+voiceBotName+" take this", mentionOf(voiceBotName))

	if targets := router.route(from, &msg, voices); len(targets) != 1 || targets[0].conv.agent != "ana" {
		t.Fatalf("route = %+v, want the channels agent ana to answer", targets)
	}
}

func TestIgnoresApplyOnlyToTheVoiceOwnBot(t *testing.T) {
	router, house := houseRouter()
	voices := []gateway.AgentVoice{voiceOf(t, "bob", "", gateway.ReplyOnMention)}
	voices[0].Ignores = gateway.BotTriggers{Mentions: true}
	msg := groupText("@bob take this")

	if targets := router.route(house, &msg, voices); len(targets) != 1 || targets[0].conv.agent != "bob" {
		t.Fatalf("route = %+v, want tokenless bob to take the message through the house", targets)
	}
}
