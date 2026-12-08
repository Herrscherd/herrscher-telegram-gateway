package telegram

import (
	"log/slog"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
)

func TestConnectorNoticeIsSentAsPlainTextWithoutEntities(t *testing.T) {
	text := "*gras* _italique_ `code` <b>gras</b> [lien](https://a.test) @everyone"
	notice := contracts.Notice{Code: contracts.CodeConnectorNotice, Args: []contracts.Arg{contracts.Text("Text", text)}}
	for _, lang := range []i18n.Language{i18n.English, i18n.French} {
		msgs, err := newMessages(lang, slog.New(slog.DiscardHandler))
		if err != nil {
			t.Fatal(err)
		}
		got, err := msgs.notice(lang, notice)
		if err != nil {
			t.Fatal(err)
		}
		if got.text != text {
			t.Errorf("%v: connector text = %q, want it verbatim %q", lang, got.text, text)
		}
		if len(got.entities) != 0 {
			t.Errorf("%v: connector text carries %d entities, want none so that markup is never interpreted", lang, len(got.entities))
		}
	}
}
