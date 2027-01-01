package telegram

import (
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/tgctl"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
)

func admittedIDs(chats []gateway.AdmittedChat) []string {
	ids := make([]string, 0, len(chats))
	for _, chat := range chats {
		ids = append(ids, chat.ID)
	}
	return ids
}

func TestAdmittedChatsListsTheOwnerThenUsersThenGroupsSortedOnce(t *testing.T) {
	fake := newFakeTelegram(t)
	fake.chats[testOwner] = tgctl.Chat{ID: testOwner, Type: chatTypePrivate, FirstName: "Ana", LastName: "Ruiz"}
	fake.chats[7] = tgctl.Chat{ID: 7, Type: chatTypePrivate, Username: "bob"}
	fake.chats[-100200] = tgctl.Chat{ID: -100200, Type: chatTypeSuper, Title: "Team"}
	chatGateway := startGateway(t, fake, nil, map[string]string{usersSetting: "7, 42, 5", chatsSetting: "-100200,-100500"})

	got, err := chatGateway.AdmittedChats(t.Context())
	if err != nil {
		t.Fatalf("admitted chats: %v", err)
	}
	want := []gateway.AdmittedChat{
		{ID: "42", Title: "Ana Ruiz"},
		{ID: "5"},
		{ID: "7", Title: "bob"},
		{ID: "-100500", Shared: true},
		{ID: "-100200", Title: "Team", Shared: true},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("admitted chats = %+v, want %+v", got, want)
	}
}

func TestAChatTitleIsReadOnceAndAnUnreadableOneIsReadAgain(t *testing.T) {
	fake := newFakeTelegram(t)
	fake.chats[testOwner] = tgctl.Chat{ID: testOwner, Type: chatTypePrivate, FirstName: "Ana"}
	fake.chats[8] = tgctl.Chat{ID: 8, Type: chatTypePrivate}
	chatGateway := startGateway(t, fake, nil, map[string]string{usersSetting: "7, 8", chatsSetting: "-100200"})

	first, err := chatGateway.AdmittedChats(t.Context())
	if err != nil {
		t.Fatalf("first read: %v", err)
	}
	readsAfterFirst := len(fake.callsTo("getChat"))
	second, err := chatGateway.AdmittedChats(t.Context())
	if err != nil {
		t.Fatalf("second read: %v", err)
	}
	if !slices.Equal(first, second) {
		t.Fatalf("second listing %+v differs from %+v", second, first)
	}
	if again := len(fake.callsTo("getChat")) - readsAfterFirst; again != 3 {
		t.Fatalf("second listing asked Telegram %d times, want only the 3 chats without a title", again)
	}
}

func TestAnUnresponsiveTitleReadIsBounded(t *testing.T) {
	fake := newFakeTelegram(t)
	fake.hang[testOwner] = true
	fake.chats[-100200] = tgctl.Chat{ID: -100200, Type: chatTypeSuper, Title: "Team"}
	chatGateway := startGateway(t, fake, nil, map[string]string{chatsSetting: "-100200"})
	chatGateway.titles.wait = 50 * time.Millisecond

	started := time.Now()
	got, err := chatGateway.AdmittedChats(t.Context())
	if err != nil {
		t.Fatalf("admitted chats: %v", err)
	}
	if elapsed := time.Since(started); elapsed > waitLimit {
		t.Fatalf("listing waited %v for a hung title", elapsed)
	}
	if len(got) != 2 || got[0].Title != "" || got[1].Title != "Team" {
		t.Fatalf("listing = %+v, want the hung title empty and the others kept", got)
	}
}

func TestHungTitlesAreAwaitedTogetherAndKeepTheirChats(t *testing.T) {
	const people, wait = 8, 300 * time.Millisecond
	fake := newFakeTelegram(t)
	ids := make([]string, 0, people)
	for id := int64(1); id <= people; id++ {
		fake.hang[id] = true
		ids = append(ids, formatID(id))
	}
	chatGateway := startGateway(t, fake, nil, map[string]string{usersSetting: strings.Join(ids, ",")})
	chatGateway.titles.wait = wait

	started := time.Now()
	got, err := chatGateway.AdmittedChats(t.Context())
	if err != nil {
		t.Fatalf("admitted chats: %v", err)
	}
	if elapsed := time.Since(started); elapsed >= people*wait/2 {
		t.Fatalf("listing waited %v, one wait per chat", elapsed)
	}
	if listed := admittedIDs(got)[1:]; !slices.Equal(listed, ids) {
		t.Fatalf("listing = %v, want %v after the owner", listed, ids)
	}
}

func TestAdmitChatAdmitsAPersonThroughTheUsersSettingAndListensAtOnce(t *testing.T) {
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	ctrl.live("tg-99", "99")
	chatGateway := startGateway(t, fake, ctrl, nil)

	fake.push(privateText(1, 10, testStranger, "before"), privateText(2, 11, testOwner, "ping"))
	ctrl.waitFor(t, "the owner's message", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) == 1 })
	if len(ctrl.submitted["tg-99"]) != 0 {
		t.Fatalf("a stranger was heard before admission: %+v", ctrl.submitted["tg-99"])
	}

	var stored []string
	keep := func(key, value string) error {
		stored = append(stored, key+"="+value)
		return nil
	}
	if err := chatGateway.AdmitChat(t.Context(), "99", keep); err != nil {
		t.Fatalf("admit: %v", err)
	}
	if !slices.Equal(stored, []string{usersSetting + "=99"}) {
		t.Fatalf("stored settings = %v", stored)
	}

	fake.push(privateText(3, 12, testStranger, "after"))
	ctrl.waitFor(t, "the admitted person's message", func(c *fakeControl) bool { return len(c.submitted["tg-99"]) == 1 })
}

func TestAdmitChatAddsAGroupToTheChatsSettingInOrder(t *testing.T) {
	fake := newFakeTelegram(t)
	chatGateway := startGateway(t, fake, nil, map[string]string{chatsSetting: "-100200"})

	var stored []string
	keep := func(key, value string) error {
		stored = append(stored, key+"="+value)
		return nil
	}
	if err := chatGateway.AdmitChat(t.Context(), "-100500", keep); err != nil {
		t.Fatalf("admit: %v", err)
	}
	if !slices.Equal(stored, []string{chatsSetting + "=-100500,-100200"}) {
		t.Fatalf("stored settings = %v", stored)
	}
	got, err := chatGateway.AdmittedChats(t.Context())
	if err != nil {
		t.Fatalf("admitted chats: %v", err)
	}
	if !slices.Contains(got, gateway.AdmittedChat{ID: "-100500", Shared: true}) {
		t.Fatalf("the admitted group is not listed: %+v", got)
	}
}

func TestAdmitChatRefusesWhatIsNotANonZeroNumericChat(t *testing.T) {
	fake := newFakeTelegram(t)
	chatGateway := startGateway(t, fake, nil, nil)
	kept := false
	keep := func(string, string) error {
		kept = true
		return nil
	}
	for _, chat := range []string{"", " ", "0", "-0", "abc", "12x"} {
		if err := chatGateway.AdmitChat(t.Context(), chat, keep); !errors.Is(err, gateway.ErrChatRefused) {
			t.Fatalf("admit %q = %v, want ErrChatRefused", chat, err)
		}
	}
	if kept {
		t.Fatal("a refused chat was stored")
	}
}

func TestAnAdmittedChatIsNotStoredAgain(t *testing.T) {
	fake := newFakeTelegram(t)
	chatGateway := startGateway(t, fake, nil, map[string]string{usersSetting: "7", chatsSetting: "-100200"})
	calls := 0
	keep := func(string, string) error {
		calls++
		return nil
	}
	for _, chat := range []string{"42", "7", "-100200"} {
		if err := chatGateway.AdmitChat(t.Context(), chat, keep); err != nil {
			t.Fatalf("admit %s: %v", chat, err)
		}
	}
	if calls != 0 {
		t.Fatalf("keep was called %d times for chats already admitted", calls)
	}
}

func TestAFailedKeepAdmitsNothing(t *testing.T) {
	errKeep := errors.New("settings store refused")
	fake := newFakeTelegram(t)
	ctrl := newFakeControl()
	ctrl.live("tg-42", "42")
	ctrl.live("tg-99", "99")
	chatGateway := startGateway(t, fake, ctrl, nil)

	keep := func(string, string) error { return errKeep }
	if err := chatGateway.AdmitChat(t.Context(), "99", keep); !errors.Is(err, errKeep) {
		t.Fatalf("admit = %v, want the keep error", err)
	}
	got, err := chatGateway.AdmittedChats(t.Context())
	if err != nil {
		t.Fatalf("admitted chats: %v", err)
	}
	if slices.Contains(admittedIDs(got), "99") {
		t.Fatalf("a chat the store refused is listed: %+v", got)
	}
	fake.push(privateText(1, 10, testStranger, "hi"), privateText(2, 11, testOwner, "ping"))
	ctrl.waitFor(t, "the owner's message", func(c *fakeControl) bool { return len(c.submitted["tg-42"]) == 1 })
	if len(ctrl.submitted["tg-99"]) != 0 {
		t.Fatalf("a refused stranger was heard: %+v", ctrl.submitted["tg-99"])
	}
}

func TestConcurrentAdmissionsKeepEveryChat(t *testing.T) {
	fake := newFakeTelegram(t)
	chatGateway := startGateway(t, fake, nil, nil)

	var mu sync.Mutex
	var stored string
	keep := func(_, value string) error {
		mu.Lock()
		defer mu.Unlock()
		stored = value
		return nil
	}
	var admitting sync.WaitGroup
	errs := make(chan error, 2)
	for _, chat := range []string{"98", "99"} {
		admitting.Go(func() { errs <- chatGateway.AdmitChat(t.Context(), chat, keep) })
	}
	admitting.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("admit: %v", err)
		}
	}
	mu.Lock()
	defer mu.Unlock()
	if stored != "98,99" {
		t.Fatalf("the last stored list is %q, want both chats", stored)
	}
}

func TestTheGatewaySetCarriesTheChatPort(t *testing.T) {
	fake := newFakeTelegram(t)
	set, err := newGatewaySet(t.Context(), contracts.PluginConfig{Settings: map[string]string{tokenSetting: testToken, ownerSetting: "42"}}, fake.server.URL, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("build the gateway set: %v", err)
	}
	gate, ok := gateway.ChatGateOf(set.Gateway)
	if !ok {
		t.Fatalf("gateway %T carries no chat port", set.Gateway)
	}
	got, err := gate.AdmittedChats(t.Context())
	if err != nil {
		t.Fatalf("admitted chats: %v", err)
	}
	if len(got) != 1 || got[0].ID != "42" {
		t.Fatalf("admitted chats = %+v, want the owner alone", got)
	}
}
