package telegram

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestAnUnknownNoticeCodeIsShownWithItsKeyAndArgsInEachLanguage(t *testing.T) {
	notice := contracts.Notice{Code: contracts.Code(9999), Args: []contracts.Arg{contracts.Text("Name", "x")}}
	const want = "code.9999 Name=x"
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		if got := renderNoticeText(t, lang, notice); got != want {
			t.Errorf("unknown notice in %v = %q, want %q", lang, got, want)
		}
	}
}
