package agent

import (
	"errors"

	"github.com/yetone/magpie/internal/provider"
)

func init() {
	provider.OnModelPrefixMoved(moveProviderPrefixRefs)
}

// moveProviderPrefixRefs moves what each agent asks for a provider's
// models from the prefix it was listed by to the one it is listed by now,
// as a provider's Prefix changing does. A hand-wired provider named
// magpie is the user's, and its values stay theirs.
func moveProviderPrefixRefs(_, from, to string) error {
	if from == "" || from == to {
		return nil
	}
	renamed := func(ref string) (string, bool) {
		now := provider.MovedRef(ref, from, to, false)
		return now, now != ref
	}
	type move struct {
		a        *Agent
		key, val string
	}
	var moves []move
	var kept []*Agent
	for _, a := range Detected() {
		if a.handWired() {
			continue
		}
		if a.renameKept != nil {
			kept = append(kept, a)
		}
		vals := a.Values()
		for _, f := range a.Fields {
			v := vals[f.Key]
			if v == "" {
				continue
			}
			model, suffix, one := a.split(v)
			if !one {
				continue // a list of models is the user's own, moved by RenameRefs
			}
			nv := provider.MovedRef(model, from, to, false)
			if nv == model {
				continue
			}
			moves = append(moves, move{a, f.Key, nv + suffix})
		}
	}
	// what magpie remembers moves first: a field's Set reads it
	for _, a := range kept {
		a.renameKept(renamed)
	}
	var errs []error
	for _, m := range moves {
		if err := m.a.Apply(m.key, m.val); err != nil {
			errs = append(errs, err)
		}
	}
	for _, a := range Detected() {
		if a.handWired() || a.RenameRefs == nil {
			continue
		}
		if _, err := a.RenameRefs(from, to); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
