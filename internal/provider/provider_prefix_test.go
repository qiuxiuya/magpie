package provider

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/settings"
)

func prefixHome(t *testing.T) {
	t.Helper()
	isolate(t)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
}

// A provider's models are listed under its custom Prefix rather than its
// ID, and the ID still names them as a fallback.
func TestProviderPrefix(t *testing.T) {
	prefixHome(t)
	p := &Provider{ID: "relay", Name: "Relay", Prefix: "mine", Chat: "http://127.0.0.1:1/v1", Key: "k", Models: []string{"m1", "m2"}}
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}
	p, err := Find("relay")
	if err != nil || p.Prefix != "mine" || p.ModelPrefix() != "mine" {
		t.Fatalf("saved prefix: %+v %v", p, err)
	}
	ids := func(es []Entry) []string {
		out := make([]string, 0, len(es))
		for _, e := range es {
			out = append(out, e.ID)
		}
		return out
	}
	shown, _ := CatalogFor("claude")
	if got := ids(shown); !slices.Contains(got, "mine/m1") || !slices.Contains(got, "mine/m2") || slices.Contains(got, "relay/m1") {
		t.Fatalf("catalog ids: %v", got)
	}
	for _, ref := range []string{"mine/m1", "relay/m1"} {
		if got, model, ok := Resolve(ref); !ok || got.ID != "relay" || model != "m1" {
			t.Errorf("Resolve(%q): %s %q %v", ref, got.ID, model, ok)
		}
	}
	if got := CanonicalRef("mine/m1"); got != "relay/m1" {
		t.Errorf("CanonicalRef = %q", got)
	}
	if got := PublicRef("relay/m1"); got != "mine/m1" {
		t.Errorf("PublicRef = %q", got)
	}
	if pub := PublicRefs(); pub == nil || pub("relay/m1") != "mine/m1" {
		t.Errorf("PublicRefs did not map the custom prefix")
	}
	// a routing group member saved by the public prefix is kept under the
	// provider's own id, as other refs magpie keeps are
	if err := SaveGroup(Group{ID: "mix", Name: "Mix", Members: []string{"mine/m1"}}); err != nil {
		t.Fatal(err)
	}
	if g, _, ok := FindGroup("group/mix"); !ok || !slices.Equal(g.Members, []string{"relay/m1"}) {
		t.Fatalf("group members: %+v %v", g.Members, ok)
	}
	if _, model, ok := Resolve("mine/m2"); !ok || model != "m2" {
		t.Fatalf("prefixed model not resolved: %q %v", model, ok)
	}
}

// A provider's prefix is refused when it is reserved, a provider's id or
// name, another provider's prefix, or a routing group's prefix. A new
// provider's id likewise can't take an existing model prefix.
func TestProviderPrefixRefused(t *testing.T) {
	prefixHome(t)
	if err := Save(Provider{ID: "relay", Name: "Relay", Chat: "http://127.0.0.1:1/v1", Key: "k", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "other", Name: "Other", Chat: "http://127.0.0.1:2/v1", Key: "k", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "grp1", Name: "Grp", Chat: "http://127.0.0.1:3/v1", Key: "k", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	if err := SaveGroup(Group{ID: "g1", Name: "G1", Prefix: "grp", Members: []string{"relay/m1"}}); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "third", Name: "Third", Prefix: "good", Chat: "http://127.0.0.1:4/v1", Key: "k", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"relay", "other", "Relay", "grp", "good", "magpie", "group", "auto", "two words", "bad_prefix"} {
		p := Provider{ID: "probe", Name: "Probe", Prefix: bad, Chat: "http://127.0.0.1:9/v1", Key: "k", Models: []string{"m1"}}
		if err := Save(p); err == nil {
			t.Errorf("prefix %q taken", bad)
		}
	}
	// a group can't take a provider's custom model prefix either
	if err := SaveGroup(Group{ID: "g2", Name: "G2", Prefix: "good", Members: []string{"relay/m1"}}); err == nil {
		t.Error("a routing group took a provider's model prefix")
	}
	// a new provider under an existing prefix gets the next free id
	id, err := Add(Provider{Name: "good", Chat: "http://127.0.0.1:5/v1", Key: "k", Models: []string{"m1"}})
	if err != nil || id == "good" || !strings.HasPrefix(id, "good-") {
		t.Fatalf("new provider under a prefix: %q %v", id, err)
	}
}

// Changing a provider's model prefix moves its settings refs, fallbacks
// and routing-group members to the new prefix, and clearing it moves
// them back to the provider's id.
func TestProviderPrefixMovesRefs(t *testing.T) {
	prefixHome(t)
	p := &Provider{ID: "relay", Name: "Relay", Prefix: "mine", Chat: "http://127.0.0.1:1/v1", Key: "k", Models: []string{"m1", "m2"}}
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}
	if err := SaveGroup(Group{ID: "mix", Name: "Mix", Members: []string{"mine/m1"}}); err != nil {
		t.Fatal(err)
	}
	s := settings.Load()
	s.HiddenModels = map[string][]string{"codex": {"mine/m1"}}
	s.Fallback = []string{"mine/m2"}
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	p, _ = Find("relay")
	p.Fallback = []string{"mine/m2"}
	p.Prefix = "alt"
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}
	p, _ = Find("relay")
	if p.Prefix != "alt" || !slices.Equal(p.Fallback, []string{"alt/m2"}) {
		t.Fatalf("provider after prefix change: %+v", p)
	}
	g, _, ok := FindGroup("group/mix")
	if !ok || !slices.Equal(g.Members, []string{"relay/m1"}) {
		t.Fatalf("group after prefix change: %+v %v", g, ok)
	}
	s = settings.Load()
	if !slices.Equal(s.HiddenModels["codex"], []string{"alt/m1"}) || !slices.Equal(s.Fallback, []string{"alt/m2"}) {
		t.Fatalf("settings after prefix change: %+v %+v", s.HiddenModels, s.Fallback)
	}
	// clearing the prefix returns the public refs to the provider's id
	p, _ = Find("relay")
	p.Prefix = ""
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}
	p, _ = Find("relay")
	g, _, _ = FindGroup("group/mix")
	s = settings.Load()
	if p.Prefix != "" || !slices.Equal(p.Fallback, []string{"relay/m2"}) || !slices.Equal(g.Members, []string{"relay/m1"}) ||
		!slices.Equal(s.HiddenModels["codex"], []string{"relay/m1"}) || !slices.Equal(s.Fallback, []string{"relay/m2"}) {
		t.Fatalf("refs after clearing prefix: %+v / %+v / %+v / %+v", p.Fallback, g.Members, s.HiddenModels, s.Fallback)
	}
}

// A disabled pattern naming a provider's model by its custom prefix
// disables it, and follows the prefix when it changes.
func TestProviderPrefixDisabled(t *testing.T) {
	prefixHome(t)
	p := &Provider{ID: "relay", Name: "Relay", Prefix: "mine", Chat: "http://127.0.0.1:1/v1", Key: "k", Models: []string{"m1", "m2"}}
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}
	if err := DisableModels("mine/m2"); err != nil {
		t.Fatal(err)
	}
	if pat, off := ModelDisabled("relay", "m2"); !off || pat != "mine/m2" {
		t.Fatalf("ModelDisabled by public prefix: %q %v", pat, off)
	}
	if pat, off := IDDisabled("relay/m2"); !off || pat != "mine/m2" {
		t.Fatalf("IDDisabled by internal id: %q %v", pat, off)
	}
	if !DisabledBy("mine/*", "relay", "m2") {
		t.Error("a wildcard under the public prefix didn't disable the model")
	}
	p, _ = Find("relay")
	p.Prefix = "alt"
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}
	if list := DisabledModels(); !slices.Equal(list, []string{"alt/m2"}) {
		t.Fatalf("disabled patterns after prefix change: %v", list)
	}
	for _, id := range []string{"alt/m2", "relay/m2"} {
		if pat, off := IDDisabled(id); !off || pat != "alt/m2" {
			t.Errorf("IDDisabled(%q): %q %v", id, pat, off)
		}
	}
}

// A renamed provider keeps its custom model prefix, and an id another
// provider uses as its model prefix is refused.
func TestProviderPrefixRename(t *testing.T) {
	prefixHome(t)
	p := &Provider{ID: "relay", Name: "Relay", Prefix: "mine", Chat: "http://127.0.0.1:1/v1", Key: "k", Models: []string{"m1"}}
	if err := Save(*p); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "other", Name: "Other", Prefix: "take", Chat: "http://127.0.0.1:2/v1", Key: "k", Models: []string{"m1"}}); err != nil {
		t.Fatal(err)
	}
	if err := Rename("relay", "take"); err == nil {
		t.Error("renamed onto another provider's model prefix")
	}
	if err := Rename("relay", "relay2"); err != nil {
		t.Fatal(err)
	}
	p, err := Find("relay2")
	if err != nil || p.Prefix != "mine" || p.ModelRef("m1") != "mine/m1" {
		t.Fatalf("renamed: %+v %v", p, err)
	}
	saved, _ := CatalogFor("claude")
	if !slices.ContainsFunc(saved, func(e Entry) bool { return e.ID == "mine/m1" }) {
		got := make([]string, 0, len(saved))
		for _, e := range saved {
			got = append(got, e.ID)
		}
		t.Fatalf("catalog after rename: %v", got)
	}
	if got, model, ok := Resolve("mine/m1"); !ok || got.ID != "relay2" || model != "m1" {
		t.Fatalf("prefixed ref after rename: %s %q %v", got.ID, model, ok)
	}
}
