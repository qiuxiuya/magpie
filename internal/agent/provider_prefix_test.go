package agent

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/edit"
	"github.com/yetone/magpie/internal/provider"
)

// Changing a provider's model prefix moves the agents on its models to
// the new refs, fields and catalogs alike.
func TestProviderPrefixMovesAgentsOnIt(t *testing.T) {
	home := syncHome(t)
	if err := provider.Save(provider.Provider{ID: "relay", Name: "Relay", Prefix: "mine", Key: "k", Chat: "http://127.0.0.1:1/v1", Models: []string{"m1", "m2"}}); err != nil {
		t.Fatal(err)
	}
	codexCfg := filepath.Join(home, ".codex", "config.toml")
	codexCat := filepath.Join(home, ".codex", "magpie-models.json")
	writeFile(t, codexCfg, "model = \"mine/m1\"\nmodel_provider = \"magpie\"\nmodel_catalog_json = '"+codexCat+"'\n")
	writeFile(t, codexCat, `{"models":[]}`)
	piModels := filepath.Join(home, ".pi", "agent", "models.json")
	piSettings := filepath.Join(home, ".pi", "agent", "settings.json")
	writeFile(t, piModels, `{"providers":{"magpie":{"name":"magpie","models":[]}}}`)
	writeFile(t, piSettings, `{"defaultProvider":"magpie","defaultModel":"mine/m2"}`)
	setUpInMagpie("pi")
	SyncCatalog()

	p, err := provider.Find("relay")
	if err != nil {
		t.Fatal(err)
	}
	p.Prefix = "alt"
	if err := provider.Save(*p); err != nil {
		t.Fatal(err)
	}
	if v, _ := edit.GetTOMLTop(codexCfg, "model"); v != "alt/m1" {
		t.Errorf("codex model = %q, want alt/m1", v)
	}
	if v, _ := edit.GetJSON(piSettings, "defaultModel"); v != "alt/m2" {
		t.Errorf("pi defaultModel = %v, want alt/m2", v)
	}
	SyncCatalog()
	if cat := readFile(codexCat); !strings.Contains(cat, "alt/m1") || strings.Contains(cat, "mine/m1") {
		t.Errorf("codex catalog still has the old ref:\n%s", cat)
	}
}
