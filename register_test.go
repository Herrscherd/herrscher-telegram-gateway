package telegram

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestManifestDeclaresDisplayIdentity(t *testing.T) {
	for _, p := range plugin.Default.Gateways() {
		if p.Manifest.Kind == gatewayKind {
			assertDisplayIdentity(t, p.Manifest)
			assertDisplayIdentity(t, (&Gateway{}).Manifest())
			return
		}
	}
	t.Fatal("telegram gateway did not self-register into plugin.Default")
}

func assertDisplayIdentity(t *testing.T, manifest contracts.Manifest) {
	t.Helper()
	if manifest.DisplayName != "Telegram" || manifest.Logo != "telegram" {
		t.Fatalf("display identity = %q/%q, want Telegram/telegram", manifest.DisplayName, manifest.Logo)
	}
}
