package gateway

import (
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/magpie/internal/access"
	"github.com/yetone/magpie/internal/provider"
)

// A provider with a model Prefix is listed and asked for as
// <prefix>/<model>, while its own id still names the same model.
func TestProviderPrefixRoutesAndLists(t *testing.T) {
	fresh(t)
	f := &fake{t: t, ctype: "application/json", reply: `{"id":"from-relay","choices":[{"index":0,"message":{"role":"assistant","content":"hi"},"finish_reason":"stop"}]}`}
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	p := provider.Provider{ID: "relay", Name: "Relay", Prefix: "mine", Chat: up.URL + "/v1", Key: "k", Models: []string{"m1", "m2"}}
	if err := provider.Save(p); err != nil {
		t.Fatal(err)
	}
	ids := listedIDs(t, httptest.NewRequest("GET", "/v1/models", nil))
	if !slices.Contains(ids, "mine/m1") || slices.Contains(ids, "relay/m1") {
		t.Fatalf("/v1/models: %v", ids)
	}
	post := func(model, secret string) (int, string, string) {
		r := httptest.NewRequest("POST", "/v1/chat/completions", strings.NewReader(`{"model":"`+model+`","messages":[{"role":"user","content":"hi"}]}`))
		if secret != "" {
			r.Header.Set("Authorization", "Bearer "+secret)
		}
		rec := httptest.NewRecorder()
		New().Handler().ServeHTTP(rec, r)
		return rec.Code, rec.Header().Get("X-Magpie-Provider"), rec.Body.String()
	}
	for _, model := range []string{"mine/m1", "relay/m1"} {
		if code, by, body := post(model, ""); code != 200 || by != "relay" {
			t.Fatalf("%s: %d by %q: %s", model, code, by, body)
		}
	}
	keys, secrets := newCaller(t, "Held")
	if _, err := access.Update("models-key", access.Change{Key: keys[0].ID, Models: []string{"mine/m1"}}); err != nil {
		t.Fatal(err)
	}
	if code, _, body := post("mine/m1", secrets[0]); code != 200 {
		t.Fatalf("a key held to the prefixed model: %d: %s", code, body)
	}
	if code, _, _ := post("mine/m2", secrets[0]); code == 200 {
		t.Fatal("a key held to mine/m1 reached mine/m2")
	}
	if code, _, body := post("relay/m1", secrets[0]); code != 200 {
		t.Fatalf("a key held to mine/m1 reached the provider's own id: %d: %s", code, body)
	}
	// the key's models move with the provider's prefix; both the new ref
	// and the old one still route for it
	found, err := provider.Find("relay")
	if err != nil {
		t.Fatal(err)
	}
	found.Prefix = "alt"
	if err := provider.Save(*found); err != nil {
		t.Fatal(err)
	}
	ids = listedIDs(t, httptest.NewRequest("GET", "/v1/models", nil))
	if !slices.Contains(ids, "alt/m1") || slices.Contains(ids, "mine/m1") {
		t.Fatalf("/v1/models after prefix change: %v", ids)
	}
	for _, model := range []string{"alt/m1", "relay/m1"} {
		if code, _, body := post(model, secrets[0]); code != 200 {
			t.Fatalf("%s after prefix change with the key: %d: %s", model, code, body)
		}
		if code, by, body := post(model, ""); code != 200 || by != "relay" {
			t.Fatalf("%s after prefix change: %d by %q: %s", model, code, by, body)
		}
	}
	if code, _, _ := post("alt/m2", secrets[0]); code == 200 {
		t.Fatal("a key held to alt/m1 reached alt/m2 after the prefix moved")
	}
	// a disabled pattern under the new prefix refuses the model
	if err := provider.DisableModels("alt/m2"); err != nil {
		t.Fatal(err)
	}
	if code, _, body := post("alt/m2", ""); code != 403 {
		t.Fatalf("disabled alt/m2: %d: %s", code, body)
	}
	if code, _, body := post("relay/m2", ""); code != 403 {
		t.Fatalf("disabled model by the provider's own id: %d: %s", code, body)
	}
}
