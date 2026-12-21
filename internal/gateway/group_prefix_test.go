package gateway

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/provider"
)

// A routing group may have a prefix of its own in place of group/
// (provider.Group.Prefix), as a provider's ID starts its models: the
// catalog lists it as prefix/<id>, and a request names it that way, or by
// group/<id> still.
func TestGroupPrefixRoutesAndLists(t *testing.T) {
	fresh(t)
	for _, p := range []provider.Provider{
		{ID: "a", Name: "A", Key: "k", Models: []string{"ma"}},
		{ID: "b", Name: "B", Key: "k", Models: []string{"mb"}},
	} {
		f := &fake{t: t, ctype: "application/json", reply: `{"id":"from-` + p.ID + `","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}]}`}
		up := httptest.NewServer(f)
		t.Cleanup(up.Close)
		p.Chat = up.URL + "/v1"
		if err := provider.Save(p); err != nil {
			t.Fatal(err)
		}
	}
	if err := provider.SaveGroup(provider.Group{ID: "fast", Name: "Fast", Prefix: "myrelay", Members: []string{"a/ma", "b/mb"}, Routing: provider.Ordered}); err != nil {
		t.Fatal(err)
	}
	ids := listedIDs(t, httptest.NewRequest("GET", "/v1/models", nil))
	if !slices.Contains(ids, "myrelay/fast") || slices.Contains(ids, "group/fast") {
		t.Fatalf("/v1/models: %v", ids)
	}
	post := func(model, secret string) (int, string) {
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"`+model+`","messages":[{"role":"user","content":"hi"}]}`))
		if secret != "" {
			r.Header.Set("Authorization", "Bearer "+secret)
		}
		rec := httptest.NewRecorder()
		New().Handler().ServeHTTP(rec, r)
		return rec.Code, rec.Header().Get("X-Magpie-Provider")
	}
	for _, model := range []string{"myrelay/fast", "group/fast"} {
		if code, by := post(model, ""); code != 200 || by != "a" {
			t.Fatalf("%s: %d by %q", model, code, by)
		}
	}
	keys, secrets := newCaller(t, "Held")
	if _, err := access.Update("models-key", access.Change{Key: keys[0].ID, Models: []string{"myrelay/fast"}}); err != nil {
		t.Fatal(err)
	}
	if code, _ := post("myrelay/fast", secrets[0]); code != 200 {
		t.Fatalf("a key held to the group: %d", code)
	}
	if code, _ := post("a/ma", secrets[0]); code == 200 {
		t.Fatal("a key held to the group reached a member by its own id")
	}
}
