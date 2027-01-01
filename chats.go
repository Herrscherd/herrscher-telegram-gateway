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

func (t *chatTitles) of(ctx context.Context, chatID int64) string {
	t.mu.Lock()
	title, ok := t.known[chatID]
	t.mu.Unlock()
	if ok {
		return title
	}
	readCtx, cancel := context.WithTimeout(ctx, t.wait)
	defer cancel()
	chat, err := t.api.GetChat(readCtx, chatID)
	if err != nil {
		t.log.Warn("chat title unreadable", "chat", chatID, "err", err)
		return ""
	}
	title = titleOf(chat)
	if title != "" {
		t.mu.Lock()
		t.known[chatID] = title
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
	chats := make([]gateway.AdmittedChat, len(listed))
	var reads sync.WaitGroup
	for index, item := range listed {
		reads.Go(func() {
			chats[index] = gateway.AdmittedChat{ID: formatID(item.chatID), Title: g.titles.of(ctx, item.chatID), Shared: item.shared}
		})
	}
	reads.Wait()
	return chats, nil
}

// AdmitChat checks the chat, has keep store the setting that admits it, then listens to it at once; it admits nothing when keep fails.
func (g *Gateway) AdmitChat(ctx context.Context, chat string, keep gateway.KeepSetting) error {
	chatID, err := parseChatID(chat)
	if err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return g.set.admit(chatID, keep)
}

func parseChatID(chat string) (int64, error) {
	chatID, err := strconv.ParseInt(strings.TrimSpace(chat), 10, 64)
	if err != nil || chatID == 0 {
		return 0, fmt.Errorf("%w: %q", gateway.ErrChatRefused, chat)
	}
	return chatID, nil
}
