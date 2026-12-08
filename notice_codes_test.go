package telegram

import (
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
