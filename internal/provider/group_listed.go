package provider

// A routing group's "Listed as" (Group.ListedAs, 煮酒 on Discord): the
// id agents are given for it, as a model's own "Listed as" is
// (localid.go). A group's id is lowercase (GroupSlug), so a user who
// wants their agents to show GLM-5.3-Flash lists the group glm-5.3-flash
// so: the catalog names it group/GLM-5.3-Flash (Group.Ref), and every
// list and config built from the catalog with it.
//
// Inside magpie the group keeps its id: members, rules, classifiers, a
// key's limits and the usage log name it group/<id>, and a request for
// group/<listed>, in any case, is taken back to that before anything
// reads it (CanonicalRef), as a found group's auto/<model> is. group/<id>
// stays the group's too. A listed name never shadows another group: it
// is no other group's id, former id or listed name (cleanListedAs), a
// group's own id wins over a listed name written into the file by hand,
// and a bare id is a provider's model before it is a listed name
// (listedIn).

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
)

// listedLongest is how long a listed name may be.
const listedLongest = 100

// cleanPrefix is g's prefix as kept beside the groups of f (Group.Prefix):
// trimmed and lowercase, "" when it is group/ itself. It is refused for a
// group magpie found (listed by its auto/<model>), when it is not a
// provider-like id (lowercase letters, digits and dashes), when it is a
// provider's id, "group", "auto" or "magpie" (a model's first part would
// be that provider's), or when another group has it.
func cleanPrefix(g Group, groups []Group) (string, error) {
	p := strings.ToLower(strings.TrimSpace(g.Prefix))
	if p == "" {
		return "", nil
	}
	if strings.HasPrefix(g.ID, "auto-") {
		return "", fmt.Errorf("%s is a group magpie found, listed by its model's id (auto/<model>): it takes no prefix of its own", g.Name)
	}
	if p != Slug(p) {
		return "", fmt.Errorf("a group's prefix is lowercase letters, digits and dashes, starting and ending with a letter or digit, not %q", p)
	}
	switch p {
	case strings.TrimSuffix(GroupPrefix, "/"), autoID, "magpie":
		return "", fmt.Errorf("%q is taken for magpie's own ids: pick another prefix for %s", p, g.Name)
	}
	if Preset(p) != nil || slices.Contains(accountIDs, p) || customIDs()[p] {
		return "", fmt.Errorf("%q is a provider's id: pick another prefix for %s", p, g.Name)
	}
	if _, ok := PluginOf(p); ok {
		return "", fmt.Errorf("%q is a provider's id: pick another prefix for %s", p, g.Name)
	}
	if _, ok := providerPrefixes().byPrefix[p]; ok {
		return "", fmt.Errorf("%q is a provider's model prefix: pick another prefix for %s", p, g.Name)
	}
	for _, o := range groups {
		if o.ID != g.ID && strings.EqualFold(o.Prefix, p) {
			return "", fmt.Errorf("the group %s has the prefix %s already: pick another", cmp.Or(o.Name, o.ID), p)
		}
	}
	return p, nil
}

// cleanListedAs is g's listed name as kept beside the groups of f: trimmed,
// "" when it is the group's own id. It is refused when it isn't an id an
// agent's config can hold (letters, digits, dots and dashes), when the
// group is one magpie found (listed by its auto/<model>), or when it
// would name another group: that group's id, a former id or its listed
// name, in any case.
func cleanListedAs(g Group, groups []Group) (string, error) {
	l := strings.TrimSpace(g.ListedAs)
	if l == "" || l == g.ID {
		return "", nil
	}
	if strings.HasPrefix(g.ID, "auto-") {
		return "", fmt.Errorf("%s is a group magpie found, listed by its model's id (auto/<model>): it takes no name of its own to be listed as", g.Name)
	}
	if !listedName(l) {
		return "", fmt.Errorf("a group is listed as letters, digits, dots and dashes, starting with a letter or digit, at most %d, not %q", listedLongest, l)
	}
	if strings.HasPrefix(strings.ToLower(l), "auto-") {
		return "", fmt.Errorf("%q starts like the groups magpie finds (auto-…): pick another name to list %s as", l, g.Name)
	}
	for _, o := range groups {
		if o.ID == g.ID {
			continue
		}
		if strings.EqualFold(o.ID, l) || strings.EqualFold(o.ListedAs, l) || slices.ContainsFunc(o.Former, func(id string) bool { return strings.EqualFold(id, l) }) {
			return "", fmt.Errorf("group/%s names the group %s already: pick another name to list %s as", l, cmp.Or(o.Name, o.ID), g.Name)
		}
	}
	return l, nil
}

// listedTaken is the error for an id a group would take (a new group's,
// a rename's) that another group is listed as.
func listedTaken(id string, groups []Group) error {
	for _, o := range groups {
		if o.ID != id && o.ListedAs != "" && strings.EqualFold(o.ListedAs, id) {
			return fmt.Errorf("the group %s is listed as group/%s: pick another id", cmp.Or(o.Name, o.ID), o.ListedAs)
		}
	}
	return nil
}

// listedName is whether l can be a listed name: ASCII letters, digits,
// dots and dashes, a letter or digit first.
func listedName(l string) bool {
	if l == "" || len(l) > listedLongest {
		return false
	}
	for i := 0; i < len(l); i++ {
		c := l[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case (c == '.' || c == '-') && i > 0:
		default:
			return false
		}
	}
	return true
}

// listedIndex is the listed names and prefixes of the groups providers.json
// has.
type listedIndex struct {
	// byName: a listed name, lowercase, to its group's id
	byName map[string]string
	// ofID: a group's id to its listed name
	ofID map[string]string
	// byRef: a group's public ref under its own prefix (Group.Prefix),
	// lowercase, to its group's id: prefix/<listed or id>, and a former
	// id's prefix/<former> to that former id (routedGroupOf takes it on)
	byRef map[string]string
	// ofPrefix: a group's id to its prefix (Group.Prefix)
	ofPrefix map[string]string
	// ids: every group's id and former id, which a listed name never
	// takes from it
	ids map[string]bool
}

var listedMemo struct {
	sync.Mutex
	set bool
	at  *Group
	n   int
	v   listedIndex
}

// groupPrefixState is whether any saved group has a prefix of its own
// (Group.Prefix): 0 not read yet, 1 none, 2 some. CanonicalRef checks it
// before reading the saved list for a provider/model ref, which no
// listed-as group needs.
var groupPrefixState atomic.Int32

// forgetGroupIndex drops what listedGroups and groupPrefixState read:
// store calls it after a change to providers.json.
func forgetGroupIndex() {
	groupPrefixState.Store(0)
	listedMemo.Lock()
	listedMemo.set = false
	listedMemo.Unlock()
}

// hasCustomGroupPrefix reports whether a saved group has a prefix of its
// own (Group.Prefix).
func hasCustomGroupPrefix() bool {
	switch groupPrefixState.Load() {
	case 1:
		return false
	case 2:
		return true
	}
	idx := listedGroups()
	return len(idx.byRef) > 0
}

// listedGroups is the listed names of the groups saved, built again only
// when providers.json is (storedFile's parse is kept until it changes):
// CanonicalRef asks it for every group/<id> it is given.
func listedGroups() listedIndex {
	gs := storedFile().Groups
	var at *Group
	if len(gs) > 0 {
		at = &gs[0]
	}
	listedMemo.Lock()
	defer listedMemo.Unlock()
	if listedMemo.set && listedMemo.n == len(gs) && (len(gs) == 0 || listedMemo.at == at) {
		return listedMemo.v
	}
	var v listedIndex
	for _, g := range gs {
		if g.Hidden || g.ListedAs == "" && g.Prefix == "" {
			continue
		}
		if v.byName == nil {
			v.byName, v.ofID, v.byRef, v.ofPrefix, v.ids = map[string]string{}, map[string]string{}, map[string]string{}, map[string]string{}, map[string]bool{}
		}
		if g.ListedAs != "" {
			v.byName[strings.ToLower(g.ListedAs)] = g.ID
			v.ofID[g.ID] = g.ListedAs
		}
		if g.Prefix != "" {
			p := strings.ToLower(g.Prefix)
			v.ofPrefix[g.ID] = g.Prefix
			v.byRef[p+"/"+strings.ToLower(g.ID)] = g.ID
			if g.ListedAs != "" {
				v.byRef[p+"/"+strings.ToLower(g.ListedAs)] = g.ID
			}
			for _, id := range g.Former {
				v.byRef[p+"/"+strings.ToLower(id)] = id
			}
		}
	}
	if v.byName != nil {
		for _, g := range gs {
			v.ids[g.ID] = true
			for _, id := range g.Former {
				v.ids[id] = true
			}
		}
	}
	listedMemo.set, listedMemo.at, listedMemo.n, listedMemo.v = true, at, len(gs), v
	if len(v.byRef) > 0 {
		groupPrefixState.Store(2)
	} else {
		groupPrefixState.Store(1)
	}
	return v
}

// splitPrefixedRef is ref, <prefix>/<name>[:effort][1m], in its parts: the
// prefix without its slash, the name, ":<effort>" when one of
// MemberEfforts follows it, and whether Claude Code's [1m] mark does.
func splitPrefixedRef(ref string) (prefix, name, level string, marked, ok bool) {
	s := strings.TrimSpace(ref)
	s, marked = strings.CutSuffix(s, "[1m]")
	prefix, name, found := strings.Cut(s, "/")
	if !found || prefix == "" || name == "" || strings.Contains(name, "/") {
		return "", "", "", false, false
	}
	if i := strings.LastIndex(name, ":"); i > 0 && slices.Contains(MemberEfforts, strings.ToLower(name[i+1:])) {
		name, level = name[:i], ":"+strings.ToLower(name[i+1:])
	}
	return prefix, name, level, marked, true
}

// splitGroupRef is ref, group/<name>[:effort][1m], in its parts: the
// name, ":<effort>" when one of MemberEfforts follows it, and whether
// Claude Code's [1m] mark does.
func splitGroupRef(ref string) (name, level string, marked, ok bool) {
	prefix, name, level, marked, ok := splitPrefixedRef(ref)
	if !ok || prefix != strings.TrimSuffix(GroupPrefix, "/") {
		return "", "", false, false
	}
	return name, level, marked, true
}

func joinGroupRef(name, level string, marked bool) string {
	return joinPrefixedRef(strings.TrimSuffix(GroupPrefix, "/"), name, level, marked)
}

func joinPrefixedRef(prefix, name, level string, marked bool) string {
	out := prefix + "/" + name + level
	if marked {
		out += "[1m]"
	}
	return out
}

// listedCanonical is CanonicalRef of a group/<name> or of a group's
// public ref under its own prefix (Group.Prefix): the group listed as
// name, in any case, by its own id or a former id, the effort and [1m]
// after it kept; ref as it is when name is no group's listed name or
// prefix/<name>.
func listedCanonical(ref string) string {
	idx := listedGroups()
	if len(idx.byName) == 0 && len(idx.byRef) == 0 {
		return ref
	}
	prefix, name, level, marked, ok := splitPrefixedRef(ref)
	if !ok {
		return ref
	}
	if prefix == strings.TrimSuffix(GroupPrefix, "/") {
		if len(idx.byName) == 0 || idx.ids[name] {
			return ref
		}
		gid, ok := idx.byName[strings.ToLower(name)]
		if !ok {
			return ref
		}
		return joinGroupRef(gid, level, marked)
	}
	if len(idx.byRef) == 0 {
		return ref
	}
	gid, ok := idx.byRef[strings.ToLower(prefix+"/"+name)]
	if !ok {
		return ref
	}
	return joinGroupRef(gid, level, marked)
}

// listedPublic is PublicRef of a group/<id>: prefix/<listed or id> for a
// group with a prefix of its own (Group.Prefix), group/<listed> for a
// group listed so, the effort and [1m] after it kept; ref as it is for
// any other.
func listedPublic(ref string) string {
	idx := listedGroups()
	if len(idx.ofID) == 0 && len(idx.ofPrefix) == 0 {
		return ref
	}
	name, level, marked, ok := splitGroupRef(listedCanonical(ref))
	if !ok {
		return ref
	}
	if p := idx.ofPrefix[name]; p != "" {
		n := idx.ofID[name]
		if n == "" {
			n = name
		}
		return joinPrefixedRef(p, n, level, marked)
	}
	l, ok := idx.ofID[name]
	if !ok {
		return ref
	}
	return joinGroupRef(l, level, marked)
}

// ListedAsOf is the name the group id is listed as (Group.ListedAs), ""
// for none or no such group.
func ListedAsOf(id string) string {
	return listedGroups().ofID[strings.ToLower(strings.TrimSpace(id))]
}

// ListedPrefixOf is the prefix the group id is listed with (Group.Prefix),
// "" for group/<id> or no such group.
func ListedPrefixOf(id string) string {
	return listedGroups().ofPrefix[strings.ToLower(strings.TrimSpace(id))]
}

// ListedRef is the id agents are given for the group id once it is listed
// as listed (and with its prefix, when it has one): prefix/<listed>,
// group/<listed>, or group/<id> when listed is empty or the id itself, as
// cleanListedAs keeps it.
func ListedRef(id, listed string) string {
	return ListedRefWith(id, listed, ListedPrefixOf(id))
}

// ListedRefWith is ListedRef with prefix as Group.Prefix is (or will be):
// prefix/<listed or id> when one is set, group/<listed or id> otherwise.
func ListedRefWith(id, listed, prefix string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	name := id
	if l := strings.TrimSpace(listed); l != "" && l != id {
		name = l
	}
	if p := strings.ToLower(strings.TrimSpace(prefix)); p != "" {
		return p + "/" + name
	}
	return GroupPrefix + name
}

// GroupPrefixTaken reports whether a group is listed under id as its
// prefix (Group.Prefix): a provider cannot take that id, as its models
// would share the group's prefix.
func GroupPrefixTaken(id string) bool {
	return GroupPrefixListed(id)
}

// GroupPrefixListed reports whether ids listed as a prefix (Group.Prefix),
// such as the provider or regexp head a glob starts with.
func GroupPrefixListed(id string) bool {
	for _, g := range storedFile().Groups {
		if !g.Hidden && g.Prefix != "" && strings.EqualFold(g.Prefix, id) {
			return true
		}
	}
	return false
}

// listedIn is the group of all listed as the bare id, by its own id
// (GroupFor): never one a provider serves a model by that id, which is
// that provider's.
func listedIn(all []Group, id string) (string, bool) {
	i := slices.IndexFunc(all, func(g Group) bool {
		return !g.Hidden && g.ListedAs != "" && strings.EqualFold(g.ListedAs, id)
	})
	if i < 0 {
		return "", false
	}
	for _, e := range providerEntries() {
		if e.Model == id || e.ID == id {
			return "", false
		}
	}
	return GroupPrefix + all[i].ID, true
}
