package telegram

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/tgctl"

	"github.com/Herrscherd/herrscher-contracts/gateway"
)

const chatReadWait = 5 * time.Second

type chatTitles struct {
	api   bot
	log   *slog.Logger
	wait  time.Duration
	mu    sync.Mutex
	known map[int64]string
}

func (t *chatTitles) of(ctx context.Context, id int64) string {
	t.mu.Lock()
	title, ok := t.known[id]
	t.mu.Unlock()
	if ok {
		return title
	}
	readCtx, cancel := context.WithTimeout(ctx, t.wait)
	defer cancel()
	chat, err := t.api.GetChat(readCtx, id)
	if err != nil {
		t.log.Warn("chat title unreadable", "chat", id, "err", err)
		return ""
	}
	title = titleOf(chat)
	if title != "" {
		t.mu.Lock()
		t.known[id] = title
		t.mu.Unlock()
	}
	return title
}

func titleOf(chat tgctl.Chat) string {
	if chat.Title != "" {
		return chat.Title
	}
	if name := strings.TrimSpace(chat.FirstName + " " + chat.LastName); name != "" {
		return name
	}
	return chat.Username
}

// AdmittedChats lists the chats the gateway listens to, the owner first, then the allowed users and groups, each sorted by identifier.
func (g *Gateway) AdmittedChats(ctx context.Context) ([]gateway.AdmittedChat, error) {
	listed := g.set.snapshot().admittedIDs()
	chats := make([]gateway.AdmittedChat, 0, len(listed))
	for _, item := range listed {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		chats = append(chats, gateway.AdmittedChat{ID: formatID(item.id), Title: g.titles.of(ctx, item.id), Shared: item.shared})
	}
	return chats, nil
}

// AdmitChat checks the chat, has keep store the setting that admits it, then listens to it at once; it admits nothing when keep fails.
func (g *Gateway) AdmitChat(ctx context.Context, chat string, keep gateway.KeepSetting) error {
	id, err := parseChatID(chat)
	if err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return g.set.admit(id, keep)
}

func parseChatID(chat string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(chat), 10, 64)
	if err != nil || id == 0 {
		return 0, fmt.Errorf("%w: %q", gateway.ErrChatRefused, chat)
	}
	return id, nil
}
