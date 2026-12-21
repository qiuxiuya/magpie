package provider

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/yetone/magpie/internal/catalog"
	"github.com/yetone/magpie/internal/settings"
)

// ModelPrefix is the first part of p's model ids: Prefix when the user
// gave one, else the provider's id.
func (p Provider) ModelPrefix() string {
	if p.Prefix != "" {
		return p.Prefix
	}
	return p.ID
}

// ModelRef is p's model model as agents ask for it: <prefix>/<model>.
func (p Provider) ModelRef(model string) string {
	return p.ModelPrefix() + "/" + model
}

// modelPrefixOfID is the public model prefix of the provider with id,
// its custom prefix when it has one and id itself when it does not.
func modelPrefixOfID(id string) string {
	if pref := providerPrefixes().byPrefixID[strings.ToLower(id)]; pref != "" {
		return pref
	}
	return id
}

// providerPrefixIndex holds the custom model prefixes saved in
// providers.json, read once for a request holding the catalog.
type providerPrefixIndex struct {
	// idByPrefix is each custom prefix (lowercase) to its provider's id
	byPrefix map[string]string
	// prefixByID is each provider id (lowercase) to its custom prefix
	byPrefixID map[string]string
}

// hasCustomProviderPrefixes reports whether any saved provider lists its
// models under a custom prefix.
func hasCustomProviderPrefixes() bool {
	return len(providerPrefixes().byPrefix) > 0
}

func providerPrefixes() providerPrefixIndex {
	return heldOf("provider prefixes", func() providerPrefixIndex {
		var idx providerPrefixIndex
		for _, p := range storedFile().Providers {
			if p.Prefix == "" {
				continue
			}
			if idx.byPrefix == nil {
				idx.byPrefix, idx.byPrefixID = map[string]string{}, map[string]string{}
			}
			idx.byPrefix[strings.ToLower(p.Prefix)] = p.ID
			idx.byPrefixID[strings.ToLower(p.ID)] = p.Prefix
		}
		return idx
	})
}

// canonicalProviderRef takes a public <prefix>/<model> back to its
// provider's own id when the provider has a custom prefix.
func canonicalProviderRef(ref string) string {
	prefix, rest, ok := strings.Cut(ref, "/")
	if !ok || prefix == "" || rest == "" {
		return ref
	}
	id, ok := providerPrefixes().byPrefix[strings.ToLower(prefix)]
	if !ok {
		return ref
	}
	return id + "/" + rest
}

// publicProviderRef gives a provider's internal <id>/<model> the custom
// prefix it is listed by now, when it has one.
func publicProviderRef(ref string) string {
	return publicProviderRefIn(providerPrefixes(), ref)
}

// publicProviderRefIn is publicProviderRef over a prefix index snapshot.
func publicProviderRefIn(good providerPrefixIndex, ref string) string {
	prefix, rest, ok := strings.Cut(ref, "/")
	if !ok || prefix == "" || rest == "" {
		return ref
	}
	if _, isPrefix := good.byPrefix[strings.ToLower(prefix)]; isPrefix {
		return ref
	}
	custom, ok := good.byPrefixID[strings.ToLower(prefix)]
	if !ok {
		return ref
	}
	return custom + "/" + rest
}

// providerPrefixTaken says id is another provider's custom model prefix.
func providerPrefixTaken(id string, ps []Provider) bool {
	return slices.ContainsFunc(ps, func(p Provider) bool {
		return p.Prefix != "" && strings.EqualFold(p.Prefix, id)
	})
}

// cleanProviderPrefix is p.Prefix as Save keeps it: empty when there is
// none or it is the provider's own id, and refused when it is reserved,
// a provider's id or name, another provider's prefix, or a routing
// group's prefix.
func cleanProviderPrefix(p Provider, ps []Provider) (string, error) {
	pref := strings.ToLower(strings.TrimSpace(p.Prefix))
	if pref == "" || pref == p.ID {
		return "", nil
	}
	if pref != Slug(pref) {
		return "", fmt.Errorf("a provider's model prefix must be lowercase letters, digits and dashes, not %q", pref)
	}
	switch pref {
	case "magpie", autoID, strings.TrimSuffix(GroupPrefix, "/"):
		return "", fmt.Errorf("%q is reserved for magpie's own ids; pick another model prefix", pref)
	}
	if GroupPrefixTaken(pref) {
		return "", fmt.Errorf("%q is a routing group's prefix (<prefix>/<group>); pick another model prefix", pref)
	}
	if Preset(pref) != nil || subscriptionID(pref) || customIDs()[pref] {
		return "", fmt.Errorf("%q is a provider's id; pick another model prefix", pref)
	}
	for _, q := range ps {
		if q.ID == p.ID {
			continue
		}
		switch {
		case strings.EqualFold(q.ID, pref):
			return "", fmt.Errorf("%q is a provider's id; pick another model prefix", pref)
		case slices.ContainsFunc(q.Was, func(id string) bool { return strings.EqualFold(id, pref) }):
			return "", fmt.Errorf("%q is a provider's former id; pick another model prefix", pref)
		case q.Prefix != "" && strings.EqualFold(q.Prefix, pref):
			return "", fmt.Errorf("%q is another provider's model prefix; pick another", pref)
		case strings.TrimSpace(q.Name) != "" && strings.EqualFold(strings.TrimSpace(q.Name), pref):
			return "", fmt.Errorf("%q is a provider's name; pick another model prefix", pref)
		}
	}
	return pref, nil
}

var modelPrefixHooks []func(pid, from, to string) error

// OnModelPrefixMoved registers a store that keeps model refs by a
// provider's public model prefix, told after Save moves them.
func OnModelPrefixMoved(f func(pid, from, to string) error) {
	modelPrefixHooks = append(modelPrefixHooks, f)
}

// moveModelPrefixRefs moves the settings that name p's models by the
// public prefix from to now, as a provider's Prefix changing does.
func moveModelPrefixRefs(pid, from, to string) error {
	if from == "" || from == to {
		return nil
	}
	var errs []error
	move := func(ref string) string { return MovedRef(ref, from, to, false) }
	s := settings.Load()
	changed := false
	for _, m := range []map[string][]string{s.HiddenModels, s.PickedModels, s.OrderedModels, s.FastPicks, s.UltraPicks, s.Visible} {
		for agent, ids := range m {
			if out, ok := MoveList(ids, move); ok {
				m[agent], changed = out, true
			}
		}
	}
	if out, ok := MoveList(s.Fallback, move); ok {
		s.Fallback, changed = out, true
	}
	if n := move(s.Searcher); n != s.Searcher {
		s.Searcher, changed = n, true
	}
	if out, ok := MoveList(s.SearcherThen, move); ok {
		s.SearcherThen, changed = out, true
	}
	if out, ok := MoveList(s.DisabledModels, move); ok {
		s.DisabledModels, changed = out, true
	}
	if mapJobModels(&s, move) {
		changed = true
	}
	for _, m := range s.AgentContexts {
		if moveKeys(m, move) {
			changed = true
		}
	}
	if mapEffortDeciders(&s, move) {
		changed = true
	}
	if changed {
		if err := settings.Save(s); err != nil {
			errs = append(errs, err)
		} else {
			catalog.Touched()
		}
	}
	for _, f := range modelPrefixHooks {
		if err := f(pid, from, to); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
