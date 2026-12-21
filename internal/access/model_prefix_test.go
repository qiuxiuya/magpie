package access

import (
	"maps"
	"slices"
	"testing"
)

// Changing a provider's model prefix moves the keys that name its models,
// limits and aliases from the old prefix to the new, leaving patterns and
// other providers' refs as they are.
func TestMoveModelPrefixMovesKeys(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	limit := Limit{Hours: 5, Tokens: 1000, Models: []string{"mine/m1", "other/m1"}}
	if err := Restore([]Key{
		{
			ID: "k1", Name: "CI", Secret: "sk-1",
			Models:  []string{"mine/m1", "Mine/*", "re:^Mine/", "other/m1", "group/fast"},
			Aliases: map[string]string{"fast": "mine/m2", "else": "other/m2"},
			Limit:   &limit,
			More:    []Limit{{Hours: 24, Models: []string{"mine/*"}}},
		},
		{ID: "k2", Name: "Untouched", Secret: "sk-2", Models: []string{"other/m1"}},
	}); err != nil {
		t.Fatal(err)
	}
	if err := MoveModelPrefix("relay", "mine", "alt"); err != nil {
		t.Fatal(err)
	}
	keys, err := Export()
	if err != nil {
		t.Fatal(err)
	}
	k := keys[0]
	if want := []string{"alt/m1", "alt/*", "re:^Mine/", "other/m1", "group/fast"}; !slices.Equal(k.Models, want) {
		t.Errorf("models = %v, want %v", k.Models, want)
	}
	if want := map[string]string{"fast": "alt/m2", "else": "other/m2"}; !maps.Equal(k.Aliases, want) {
		t.Errorf("aliases = %v, want %v", k.Aliases, want)
	}
	if k.Limit == nil || !slices.Equal(k.Limit.Models, []string{"alt/m1", "other/m1"}) || k.Limit.Tokens != 1000 {
		t.Errorf("limit = %+v", k.Limit)
	}
	if len(k.More) != 1 || !slices.Equal(k.More[0].Models, []string{"alt/*"}) {
		t.Errorf("more limits = %+v", k.More)
	}
	if !slices.Equal(keys[1].Models, []string{"other/m1"}) {
		t.Errorf("a key that names another provider moved: %v", keys[1].Models)
	}
}
