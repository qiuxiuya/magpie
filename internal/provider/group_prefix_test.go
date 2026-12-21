package provider

import (
	"slices"
	"strings"
	"testing"
)

// prefixed sets the group's own prefix as SaveGroup keeps it.
func prefixed(t *testing.T, id, prefix string) error {
	t.Helper()
	g := listedGroup(t, id)
	g.Prefix = prefix
	return SaveGroup(g)
}

// A routing group may be listed under a prefix of the user's own
// (Group.Prefix) in place of "group", as a provider's id starts its
// models: prefix/<id>. The catalog, agents' lists and the gateway name it
// so; inside magpie it stays group/<id>, as a listed name does.
func TestGroupPrefix(t *testing.T) {
	listedHome(t)
	if err := prefixed(t, "glm-5.3-flash", " MyRelay "); err != nil {
		t.Fatal(err)
	}
	g := listedGroup(t, "glm-5.3-flash")
	if g.Prefix != "myrelay" || g.Ref() != "myrelay/glm-5.3-flash" {
		t.Fatalf("prefix %q, ref %s", g.Prefix, g.Ref())
	}
	shown, _ := CatalogFor("claude")
	if got := ids(shown); !slices.Contains(got, "myrelay/glm-5.3-flash") || slices.Contains(got, "group/glm-5.3-flash") || !slices.Contains(got, "group/other") {
		t.Fatalf("catalog: %v", got)
	}
	for _, ref := range []string{"myrelay/glm-5.3-flash", "MYRELAY/GLM-5.3-FLASH", "myrelay/glm-5.3-flash[1m]", "group/glm-5.3-flash"} {
		found, ms, ok := FindGroup(ref)
		if !ok || found.ID != "glm-5.3-flash" || len(ms) != 1 {
			t.Errorf("FindGroup(%q): %v %s %d", ref, ok, found.ID, len(ms))
		}
	}
	for in, want := range map[string]string{
		"myrelay/glm-5.3-flash":          "group/glm-5.3-flash",
		"MYRELAY/GLM-5.3-flash:HIGH[1m]": "group/glm-5.3-flash:high[1m]",
		"myrelay/glm-5.3-flash:nonsense": "myrelay/glm-5.3-flash:nonsense",
		"group/glm-5.3-flash":            "group/glm-5.3-flash",
		"relay/m1":                       "relay/m1",
		"other/model":                    "other/model",
	} {
		if got := CanonicalRef(in); got != want {
			t.Errorf("CanonicalRef(%q) = %q, want %q", in, got, want)
		}
	}
	for in, want := range map[string]string{
		"group/glm-5.3-flash":          "myrelay/glm-5.3-flash",
		"group/glm-5.3-flash:high[1m]": "myrelay/glm-5.3-flash:high[1m]",
		"group/other":                  "group/other",
		"relay/m1":                     "relay/m1",
	} {
		if got := PublicRef(in); got != want {
			t.Errorf("PublicRef(%q) = %q, want %q", in, got, want)
		}
	}
	if p, m, ok := Resolve("myrelay/glm-5.3-flash"); !ok || p.ID != "relay" || m != "m1" {
		t.Errorf("Resolve: %s %s %v", p.ID, m, ok)
	}
	gid, ok := GroupFor("glm-5.3-flash")
	if !ok || gid != "group/glm-5.3-flash" {
		t.Errorf("GroupFor: %s %v", gid, ok)
	}
	// a name it is listed as combines with its prefix
	if err := relist(t, "glm-5.3-flash", "GLM-5.3-Flash"); err != nil {
		t.Fatal(err)
	}
	if ref := listedGroup(t, "glm-5.3-flash").Ref(); ref != "myrelay/GLM-5.3-Flash" {
		t.Fatalf("with listed name: %s", ref)
	}
	for in, want := range map[string]string{
		"myrelay/GLM-5.3-Flash": "group/glm-5.3-flash",
		"myrelay/glm-5.3-flash": "group/glm-5.3-flash",
		"group/glm-5.3-flash":   "group/glm-5.3-flash",
	} {
		if got := CanonicalRef(in); got != want {
			t.Errorf("CanonicalRef(%q) = %q, want %q", in, got, want)
		}
	}
	if got := PublicRef("group/glm-5.3-flash"); got != "myrelay/GLM-5.3-Flash" {
		t.Errorf("PublicRef = %q", got)
	}
	// cleared, listed as group/<id> again
	if err := prefixed(t, "glm-5.3-flash", ""); err != nil {
		t.Fatal(err)
	}
	if ref := listedGroup(t, "glm-5.3-flash").Ref(); ref != "group/GLM-5.3-Flash" {
		t.Fatalf("cleared prefix: %s", ref)
	}
	if CanonicalRef("myrelay/GLM-5.3-Flash") != "myrelay/GLM-5.3-Flash" {
		t.Error("old prefix still names the group")
	}
}

// A prefix is refused where a provider or another group has it, where it
// is magpie's own (group, auto, magpie), when it is not a provider-like
// id, and for a group magpie found.
func TestGroupPrefixRefused(t *testing.T) {
	listedHome(t)
	for _, bad := range []string{"relay", "group", "auto", "magpie", "claude", "two words", "bad_prefix"} {
		if err := prefixed(t, "glm-5.3-flash", bad); err == nil {
			t.Errorf("prefix %q taken", bad)
		}
	}
	if err := prefixed(t, "other", "fast"); err != nil {
		t.Fatal(err)
	}
	if err := prefixed(t, "glm-5.3-flash", "fast"); err == nil || !strings.Contains(err.Error(), "prefix") {
		t.Errorf("a prefix another group has: %v", err)
	}
	if err := SaveGroup(Group{ID: "auto-x", Name: "Auto", Auto: true, Prefix: "mine", Members: []string{"relay/m1"}}); err == nil {
		t.Error("a found group took a prefix")
	}
	// a provider cannot take a group's prefix
	if err := prefixed(t, "glm-5.3-flash", "mine"); err != nil {
		t.Fatal(err)
	}
	if err := Save(Provider{ID: "mine", Name: "Mine", Key: "k", Chat: "http://127.0.0.1:1/v1"}); err == nil {
		t.Error("a provider took a group's prefix")
	}
	if err := Rename("relay", "mine"); err == nil {
		t.Error("a provider renamed to a group's prefix")
	}
}

// Renaming a group's id keeps its prefix; the old prefixed id still
// reaches it (Former), as group/<old> does.
func TestGroupPrefixRename(t *testing.T) {
	listedHome(t)
	if err := prefixed(t, "glm-5.3-flash", "mine"); err != nil {
		t.Fatal(err)
	}
	if err := RenameGroup("glm-5.3-flash", "flash"); err != nil {
		t.Fatal(err)
	}
	g := listedGroup(t, "flash")
	if g.Prefix != "mine" || g.Ref() != "mine/flash" {
		t.Fatalf("renamed: prefix %q ref %s", g.Prefix, g.Ref())
	}
	if got := CanonicalRef("mine/glm-5.3-flash"); got != "group/glm-5.3-flash" {
		t.Errorf("old prefixed id: %q", got)
	}
	if found, _, ok := FindGroup("mine/flash"); !ok || found.ID != "flash" {
		t.Errorf("FindGroup new ref: %v %s", ok, found.ID)
	}
	if found, _, ok := FindGroup("mine/glm-5.3-flash"); !ok || found.ID != "flash" {
		t.Errorf("FindGroup old ref: %v %s", ok, found.ID)
	}
}
