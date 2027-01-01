package telegram

import (
	"testing"

	"github.com/Herrscherd/tgctl"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

const ghostBotName = "ghost_bot"

func voiceRouterFixture(t *testing.T) (*router, []gateway.AgentVoice, origin) {
	t.Helper()
	bots := newVoiceBots(nil, tgctl.User{ID: testBotID, Username: testBotName})
	anaSlot := bots.expect("ana")
	bots.admit(anaSlot, nil, tgctl.User{ID: voiceBotID, Username: voiceBotName})
	bots.admit(bots.expect("ghost"), nil, tgctl.User{ID: 111, IsBot: true, Username: ghostBotName})
	voices := []gateway.AgentVoice{
		voiceOf(t, "ana", voiceToken, gateway.ReplyInChannels, "-100500"),
		voiceOf(t, "ghost", refusedToken, gateway.ReplyOnMention),
		voiceOf(t, "bob", "", gateway.ReplyOnMention),
	}
	from := origin{slot: anaSlot, self: tgctl.User{ID: voiceBotID, Username: voiceBotName}}
	return &router{voices: bots}, voices, from
}

func groupText(text string, entities ...tgctl.Entity) tgctl.Message {
	return tgctl.Message{
		MessageID: 10, Chat: tgctl.Chat{ID: testGroup, Type: chatTypeSuper},
		From: &tgctl.User{ID: testOwner, FirstName: "Ana"}, Text: text, Entities: entities,
	}
}

func mentionOf(username string) tgctl.Entity {
	return tgctl.Entity{Type: entityMention, Offset: 0, Length: len("@" + username)}
}

func TestAChannelsAgentWithItsOwnBotLeavesAMessageNamingAnotherAddressee(t *testing.T) {
	router, voices, from := voiceRouterFixture(t)
	cases := map[string]tgctl.Message{
		"house bot mentioned":            groupText("@"+testBotName+" take this", mentionOf(testBotName)),
		"other agent bot mentioned":      groupText("@"+ghostBotName+" take this", mentionOf(ghostBotName)),
		"token-less agent named in text": groupText("@bob take this"),
	}
	for name, msg := range cases {
		t.Run(name, func(t *testing.T) {
			if len(router.route(from, &msg, voices)) > 0 {
				t.Fatalf("ana captured %q, which names another addressee", msg.Text)
			}
		})
	}
}

func TestAChannelsAgentDoesNotCountItsOwnMentionAsAnotherAddressee(t *testing.T) {
	router, voices, from := voiceRouterFixture(t)
	msg := groupText("@"+voiceBotName+" take this", mentionOf(voiceBotName))

	if router.namesOtherAddressee(from, &msg, voices) {
		t.Fatal("the agent's own mention was counted as naming another addressee")
	}
}

func TestAChannelsAgentWithItsOwnBotCapturesAPlainMessageOfItsChat(t *testing.T) {
	router, voices, from := voiceRouterFixture(t)
	msg := groupText("a plain message")

	targets := router.route(from, &msg, voices)
	if len(targets) != 1 || targets[0].conv.agent != "ana" || targets[0].text != "a plain message" {
		t.Fatalf("route = %+v", targets)
	}
}

func TestAnExplicitMentionOfTheChannelsAgentItselfIsStillRouted(t *testing.T) {
	router, voices, from := voiceRouterFixture(t)
	msg := groupText("@"+voiceBotName+" take this", mentionOf(voiceBotName))

	targets := router.route(from, &msg, voices)
	if len(targets) != 1 || targets[0].conv.agent != "ana" {
		t.Fatalf("route = %+v", targets)
	}
}

func houseRouter() (*router, origin) {
	bots := newVoiceBots(nil, tgctl.User{ID: testBotID, Username: testBotName})
	return &router{voices: bots}, origin{self: tgctl.User{ID: testBotID, Username: testBotName}}
}

func replyToHouse(text string) tgctl.Message {
	msg := groupText(text)
	msg.ReplyTo = &tgctl.Message{MessageID: 5, From: &tgctl.User{ID: testBotID, IsBot: true}}
	return msg
}

func TestAReplyToTheHouseIsCapturedByAReadyTokenlessChannelsAgentAsOnDiscord(t *testing.T) {
	voices := []gateway.AgentVoice{voiceOf(t, "bob", "", gateway.ReplyInChannels, "-100500")}
	router, house := houseRouter()
	msg := replyToHouse("a reply to the house")

	targets := router.route(house, &msg, voices)
	if len(targets) != 1 || targets[0].conv.agent != "bob" {
		t.Fatalf("route = %+v, want the channels agent bob to capture the reply alone", targets)
	}
}

func TestAReplyToATokenlessVoicesHeaderGoesToTheHouseAsOnDiscord(t *testing.T) {
	voices := []gateway.AgentVoice{voiceOf(t, "bob", "", gateway.ReplyOnMention)}
	router, house := houseRouter()
	msg := replyToHouse("and the details?")

	targets := router.route(house, &msg, voices)
	if len(targets) != 1 || targets[0].conv.agent != "" || targets[0].text != "and the details?" {
		t.Fatalf("route = %+v, want the house to answer a reply to bob's header", targets)
	}
}

func TestAChannelsAgentLeavesAMessageNamingANeverOrSigningInAgent(t *testing.T) {
	cases := map[string]struct {
		reply     gateway.ReplyRule
		signingIn bool
	}{
		"never agent":      {reply: gateway.ReplyNever},
		"signing-in agent": {reply: gateway.ReplyOnMention, signingIn: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			router, voices, from := voiceRouterFixture(t)
			voices[2] = voiceOf(t, "bob", "", tc.reply)
			if tc.signingIn {
				router.voices.expect("bob")
			}
			msg := groupText("@bob hi")
			if captured := router.route(from, &msg, voices); len(captured) != 0 {
				t.Fatalf("ana captured %q, which names bob: %+v", msg.Text, captured)
			}
		})
	}
}

func TestAHouseMentionIsStrippedFromTheTextAChannelsAgentCaptures(t *testing.T) {
	cases := map[string]struct {
		msg  tgctl.Message
		want string
	}{
		"stop after a house mention": {
			msg:  groupText("@"+testBotName+" /stop", mentionOf(testBotName)),
			want: "/stop",
		},
		"stop as a house command": {
			msg:  groupText("/stop@"+testBotName, tgctl.Entity{Type: entityCommand, Offset: 0, Length: len("/stop@" + testBotName)}),
			want: "/stop",
		},
		"prompt after a house mention": {
			msg:  groupText("@"+testBotName+" take this", mentionOf(testBotName)),
			want: "take this",
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			voices := []gateway.AgentVoice{voiceOf(t, "bob", "", gateway.ReplyInChannels, "-100500")}
			router, house := houseRouter()
			captured := false
			for _, target := range router.route(house, &tc.msg, voices) {
				if target.conv.agent != "bob" {
					continue
				}
				captured = true
				if target.text != tc.want {
					t.Fatalf("bob captures %q, want %q", target.text, tc.want)
				}
			}
			if !captured {
				t.Fatal("bob did not capture the chat")
			}
		})
	}
}
