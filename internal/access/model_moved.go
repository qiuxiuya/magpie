package access

import (
	"strings"

	"github.com/yetone/magpie/internal/provider"
)

// A key held to a provider's model is held to it under the id it is
// listed by (provider.SetModelID): the key's own "<provider>/<model>"
// moves to the new id with the model, as the provider's picks and the
// routing groups' refs do, so the user's limit keeps meaning that model.
func init() {
	provider.ModelMoved = MoveModel
	provider.OnModelPrefixMoved(MoveModelPrefix)
}

// MoveModelPrefix gives every key's models, limits and aliases naming
// from ("<provider>/<model>" or "<provider>/*") the prefix to instead,
// as a provider's custom Prefix changing does. A regular expression is
// the user's own and is left as written.
func MoveModelPrefix(_, from, to string) error {
	if from == "" || from == to {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	keys, err := load()
	if err != nil {
		return err
	}
	move := func(m string) string { return provider.MovedRef(m, from, to, false) }
	changed := false
	for i := range keys {
		if out, ok := moveModelList(keys[i].Models, move); ok {
			keys[i].Models, changed = out, true
		}
		for _, l := range append([]*Limit{keys[i].Limit}, moreLimits(&keys[i])...) {
			if l == nil {
				continue
			}
			if out, ok := moveModelList(l.Models, move); ok {
				l.Models, changed = out, true
			}
		}
		for name, ref := range keys[i].Aliases {
			if n := move(ref); n != ref {
				keys[i].Aliases[name], changed = n, true
			}
		}
	}
	if !changed {
		return nil
	}
	return save(keys)
}

func moreLimits(k *Key) []*Limit {
	out := make([]*Limit, len(k.More))
	for i := range k.More {
		out[i] = &k.More[i]
	}
	return out
}

func moveModelList(ms []string, move func(string) string) ([]string, bool) {
	if len(ms) == 0 {
		return ms, false
	}
	var out []string
	changed := false
	for _, m := range ms {
		if n := move(m); n != m {
			m, changed = n, true
		}
		if !containsFold(out, m) {
			out = append(out, m)
		}
	}
	return out, changed
}

// MoveModel gives every key's models that name from ("<provider>/<model>",
// letter case aside) to instead. A pattern ("relay/*") is the user's own
// and is left as written.
func MoveModel(from, to string) error {
	mu.Lock()
	defer mu.Unlock()
	keys, err := load()
	if err != nil {
		return err
	}
	changed := false
	for i := range keys {
		ms := keys[i].Models
		var out []string
		moved := false
		for _, m := range ms {
			if strings.EqualFold(m, from) {
				m, moved = to, true
			}
			if !containsFold(out, m) {
				out = append(out, m)
			}
		}
		if moved {
			keys[i].Models, changed = out, true
		}
	}
	if !changed {
		return nil
	}
	return save(keys)
}

func containsFold(ms []string, m string) bool {
	for _, x := range ms {
		if strings.EqualFold(x, m) {
			return true
		}
	}
	return false
}
