package telegram

import (
	"errors"
	"testing"

	"github.com/Herrscherd/tgctl"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

type stubBot struct {
	bot

	id int
}

func newLiveBots(t *testing.T) *voiceBots {
	t.Helper()
	return newVoiceBots(nil, tgctl.User{ID: testBotID, Username: testBotName})
}

func TestRenameBotMovesTheLiveBotToTheNewName(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	client := stubBot{id: 1}
	bots.admit(bots.expect("ana"), client, tgctl.User{ID: voiceBotID, Username: voiceBotName})

	if err := bots.rename("ana", "ada"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	ready, ok := bots.ownOf("ada")
	if !ok || ready.client != client {
		t.Fatalf("ada owns the live bot: got %v, %v", ready.client, ok)
	}
	if _, stillOwned := bots.ownOf("ana"); stillOwned {
		t.Fatal("ana keeps a bot after the rename")
	}
}

func TestRenamedAgentSpeaksThroughItsOwnBot(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	client := stubBot{id: 1}
	slot := bots.expect("ana")
	bots.admit(slot, client, tgctl.User{ID: voiceBotID, Username: voiceBotName})
	if err := bots.rename("ana", "ada"); err != nil {
		t.Fatalf("rename: %v", err)
	}

	if got := bots.speakerAt(address{agent: bots.agentOf(origin{slot: slot})}).api; got != client {
		t.Fatalf("speaker of the renamed agent: got %v, want its own bot", got)
	}
	if got := bots.agentOf(origin{slot: slot}); got != "ada" {
		t.Fatalf("agent of the origin after rename: got %q, want ada", got)
	}
}

func TestRenameBotLetsTheOldNameHaveNoBotAnymore(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	bots.admit(bots.expect("ana"), stubBot{id: 1}, tgctl.User{ID: voiceBotID, Username: voiceBotName})
	if err := bots.rename("ana", "ada"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if err := bots.rename("ana", "bea"); !errors.Is(err, gateway.ErrNoOwnBot) {
		t.Fatalf("rename of the old name: got %v, want ErrNoOwnBot", err)
	}
}

func TestRenameBotToTheSameNameChangesNothing(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	client := stubBot{id: 1}
	bots.admit(bots.expect("ana"), client, tgctl.User{ID: voiceBotID, Username: voiceBotName})
	if err := bots.rename("ana", "ana"); err != nil {
		t.Fatalf("rename to the same name: %v", err)
	}
	if ready, ok := bots.ownOf("ana"); !ok || ready.client != client {
		t.Fatal("same-name rename moved or dropped the bot")
	}
}

func TestRenameBotRefusesANameHeldByAnotherLiveBotWithoutChangingAnything(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	anaClient := stubBot{id: 1}
	bots.admit(bots.expect("ana"), anaClient, tgctl.User{ID: voiceBotID, Username: voiceBotName})
	bots.admit(bots.expect("ghost"), stubBot{id: 2}, tgctl.User{ID: 111, IsBot: true, Username: ghostBotName})

	if err := bots.rename("ana", "ghost"); !errors.Is(err, errBotNameTaken) {
		t.Fatalf("rename onto a live name: got %v, want errBotNameTaken", err)
	}
	if ready, ok := bots.ownOf("ana"); !ok || ready.client != anaClient {
		t.Fatal("refused rename moved the bot")
	}
	if _, ok := bots.ownOf("ghost"); !ok {
		t.Fatal("refused rename dropped the other bot")
	}
}

func TestRenameBotRefusesANameHeldByAPendingBot(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	bots.admit(bots.expect("ana"), stubBot{id: 1}, tgctl.User{ID: voiceBotID, Username: voiceBotName})
	bots.expect("bob")

	if err := bots.rename("ana", "bob"); !errors.Is(err, errBotNameTaken) {
		t.Fatalf("rename onto a signing name: got %v, want errBotNameTaken", err)
	}
}

func TestRenameBotRefusesAnInvalidNameWithoutChangingAnything(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	client := stubBot{id: 1}
	bots.admit(bots.expect("ana"), client, tgctl.User{ID: voiceBotID, Username: voiceBotName})

	if err := bots.rename("ana", "not valid!"); !errors.Is(err, errBadBotName) {
		t.Fatalf("rename to an invalid name: got %v, want errBadBotName", err)
	}
	if ready, ok := bots.ownOf("ana"); !ok || ready.client != client {
		t.Fatal("refused rename moved the bot")
	}
}

func TestRenameBotOfAnAgentWithoutABotIsRefused(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	slot := bots.expect("ana")
	bots.refuse(slot)

	if err := bots.rename("ana", "ada"); !errors.Is(err, gateway.ErrNoOwnBot) {
		t.Fatalf("rename of a refused agent: got %v, want ErrNoOwnBot", err)
	}
	if err := bots.rename("nobody", "ada"); !errors.Is(err, gateway.ErrNoOwnBot) {
		t.Fatalf("rename of an unknown agent: got %v, want ErrNoOwnBot", err)
	}
}

func TestPendingBotFinishesUnderTheNewName(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	slot := bots.expect("ana")
	if err := bots.rename("ana", "ada"); err != nil {
		t.Fatalf("rename of a pending bot: %v", err)
	}
	if !bots.signingIn("ada") || bots.signingIn("ana") {
		t.Fatal("the sign-in is not tracked under the new name")
	}

	client := stubBot{id: 1}
	if !bots.admit(slot, client, tgctl.User{ID: voiceBotID, Username: voiceBotName}) {
		t.Fatal("the pending bot was refused at admission")
	}
	if ready, ok := bots.ownOf("ada"); !ok || ready.client != client {
		t.Fatal("the pending bot did not finish under the new name")
	}
	if bots.signingIn("ada") {
		t.Fatal("the sign-in is still pending after admission")
	}
}

func TestAnAlbumStaysWholeWhenTheBotIsRenamed(t *testing.T) {
	t.Parallel()
	bots := newLiveBots(t)
	slot := bots.expect("ana")
	self := tgctl.User{ID: voiceBotID, Username: voiceBotName}
	bots.admit(slot, stubBot{id: 1}, self)
	from := origin{slot: slot, self: self}
	place := chatRef{chat: 7}

	before := albumKey(from, place)
	if err := bots.rename("ana", "ada"); err != nil {
		t.Fatalf("rename: %v", err)
	}
	if after := albumKey(from, place); after != before {
		t.Fatalf("album key = %q after the rename, want %q", after, before)
	}
	if house := albumKey(origin{self: bots.self}, place); house == before {
		t.Fatal("the album of an agent bot is mixed with the one of the house")
	}
}
