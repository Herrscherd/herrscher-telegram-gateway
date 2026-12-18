package telegram

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestUIFolderDeclaresTheBrand(t *testing.T) {
	plugin := &contracts.Plugin{Manifest: contracts.Manifest{Kind: gatewayKind}, Catalog: localeRoot{}, UI: uiFolder{}}
	if err := contracts.ValidateUI(plugin); err != nil {
		t.Fatalf("ValidateUI = %v, want nil", err)
	}
	bundle, err := contracts.LoadUI(plugin)
	if err != nil {
		t.Fatalf("LoadUI = %v, want nil", err)
	}
	if bundle.Declaration.Brand != "brand.svg" || bundle.Icons["brand.svg"] == "" {
		t.Fatalf("LoadUI = %+v, want the brand.svg mark", bundle)
	}
}
