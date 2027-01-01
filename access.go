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
	id     int64
	shared bool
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

func (l *liveSettings) admit(id int64, keep gateway.KeepSetting) error {
	l.writes.Lock()
	defer l.writes.Unlock()
	current := l.snapshot()
	if current.admitted(id) {
		return nil
	}
	next := current.with(id)
	key, value := next.listing(id)
	if err := keep(key, value); err != nil {
		return fmt.Errorf("telegram gateway: keep the admitted chat: %w", err)
	}
	l.mu.Lock()
	l.current = next
	l.mu.Unlock()
	return nil
}

func (s settings) admitted(id int64) bool {
	if id > 0 {
		return id == s.owner || s.users[id]
	}
	return s.chats[id]
}

func (s settings) with(id int64) settings {
	if id > 0 {
		s.users = withID(s.users, id)
	} else {
		s.chats = withID(s.chats, id)
	}
	return s
}

func (s settings) listing(id int64) (string, string) {
	if id > 0 {
		return usersSetting, s.users.text()
	}
	return chatsSetting, s.chats.text()
}

func (s settings) admittedIDs() []admittedID {
	var listed []admittedID
	if s.owner != 0 {
		listed = append(listed, admittedID{id: s.owner})
	}
	for _, id := range slices.Sorted(maps.Keys(s.users)) {
		if id != s.owner {
			listed = append(listed, admittedID{id: id})
		}
	}
	for _, id := range slices.Sorted(maps.Keys(s.chats)) {
		listed = append(listed, admittedID{id: id, shared: true})
	}
	return listed
}

func withID(ids idSet, id int64) idSet {
	next := make(idSet, len(ids)+1)
	maps.Copy(next, ids)
	next[id] = true
	return next
}

func (s idSet) text() string {
	ids := slices.Sorted(maps.Keys(s))
	values := make([]string, 0, len(ids))
	for _, id := range ids {
		values = append(values, formatID(id))
	}
	return strings.Join(values, ",")
}
