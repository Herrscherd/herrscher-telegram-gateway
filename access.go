package telegram

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/Herrscherd/tgctl"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

type liveSettings struct {
	writes  sync.Mutex
	mu      sync.RWMutex
	current settings
}

type admittedID struct {
	chatID int64
	shared bool
}

type keptSetting struct {
	key   string
	value string
}

func newLiveSettings(initial settings) *liveSettings {
	return &liveSettings{current: initial}
}

func (l *liveSettings) snapshot() settings {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.current
}

func (l *liveSettings) authorizes(userID int64) bool {
	return l.snapshot().authorizes(userID)
}

func (l *liveSettings) admits(msg *tgctl.Message) bool {
	return l.snapshot().admits(msg)
}

func (l *liveSettings) admit(chatID int64, keep gateway.KeepSetting) error {
	l.writes.Lock()
	defer l.writes.Unlock()
	current := l.snapshot()
	if current.admitted(chatID) {
		return nil
	}
	next := current.with(chatID)
	listing := next.listing(chatID)
	if err := keep(listing.key, listing.value); err != nil {
		return fmt.Errorf("telegram gateway: keep the admitted chat: %w", err)
	}
	l.mu.Lock()
	l.current = next
	l.mu.Unlock()
	return nil
}

func (s settings) admitted(chatID int64) bool {
	if chatID > 0 {
		return chatID == s.owner || s.users[chatID]
	}
	return s.chats[chatID]
}

func (s settings) with(chatID int64) settings {
	if chatID > 0 {
		s.users = withID(s.users, chatID)
	} else {
		s.chats = withID(s.chats, chatID)
	}
	return s
}

func (s settings) listing(chatID int64) keptSetting {
	if chatID > 0 {
		return keptSetting{key: usersSetting, value: s.users.text()}
	}
	return keptSetting{key: chatsSetting, value: s.chats.text()}
}

func (s settings) admittedIDs() []admittedID {
	var listed []admittedID
	if s.owner != 0 {
		listed = append(listed, admittedID{chatID: s.owner})
	}
	for _, chatID := range slices.Sorted(maps.Keys(s.users)) {
		if chatID != s.owner {
			listed = append(listed, admittedID{chatID: chatID})
		}
	}
	for _, chatID := range slices.Sorted(maps.Keys(s.chats)) {
		listed = append(listed, admittedID{chatID: chatID, shared: true})
	}
	return listed
}

func withID(ids idSet, chatID int64) idSet {
	next := make(idSet, len(ids)+1)
	maps.Copy(next, ids)
	next[chatID] = true
	return next
}

func (s idSet) text() string {
	ids := slices.Sorted(maps.Keys(s))
	values := make([]string, 0, len(ids))
	for _, chatID := range ids {
		values = append(values, formatID(chatID))
	}
	return strings.Join(values, ",")
}
