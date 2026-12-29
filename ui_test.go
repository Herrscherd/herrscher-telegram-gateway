package telegram

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestUIFolderDeclaresTheBrand(t *testing.T) {
	declared := &plugin.Plugin{Manifest: contracts.Manifest{Kind: gatewayKind}, Catalog: localeRoot{}, UI: uiFolder{}}
	if err := plugin.ValidateUI(declared); err != nil {
		t.Fatalf("ValidateUI = %v, want nil", err)
	}
	bundle, err := plugin.LoadUI(declared)
	if err != nil {
		t.Fatalf("LoadUI = %v, want nil", err)
	}
	if bundle.Declaration.Brand != "brand.svg" || bundle.Icons["brand.svg"] == "" {
		t.Fatalf("LoadUI = %+v, want the brand.svg mark", bundle)
	}
}
