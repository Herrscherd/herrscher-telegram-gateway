package telegram

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestEveryNoticeCodeHasItsTelegramText(t *testing.T) {
	catalog, err := i18n.NewCatalog(nil, localeRoot{})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range contracts.Codes() {
		if key := noticeKeyPrefix + code.Key(); !catalog.Has(key) {
			t.Errorf("notice code %s has no telegram text %s", code.Key(), key)
		}
	}
}

const frenchFallback = "message missing in language"

func TestEveryNoticeCodeHasItsFrenchText(t *testing.T) {
	var logs bytes.Buffer
	catalog, err := i18n.NewCatalog(bufferLog(&logs), localeRoot{})
	if err != nil {
		t.Fatal(err)
	}
	for _, code := range contracts.Codes() {
		key := noticeKeyPrefix + code.Key()
		logs.Reset()
		if rendered, err := catalog.Message(i18n.French, key, nil); rendered == key || strings.Contains(logs.String(), frenchFallback) {
			t.Errorf("notice code %s has no french text %s (%v)", code.Key(), key, err)
		}
	}
}

func bufferLog(buf *bytes.Buffer) *slog.Logger {
	return slog.New(slog.NewTextHandler(buf, nil))
}
