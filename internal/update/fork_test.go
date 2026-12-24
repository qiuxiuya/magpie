package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// The fork's own releases carry no signed SHA256SUMS: the version and each
// file come from GitHub's API, with the asset's own digest as its hash.
func TestForkReleaseWithoutSignedSums(t *testing.T) {
	body := []byte("the new fork magpie")
	sum := sha256.Sum256(body)
	digest := hex.EncodeToString(sum[:])
	asset := BinaryAsset()
	tag := "v0.0.3"

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		dl := fmt.Sprintf("/%s/releases/download/%s/%s", releaseRepo, tag, asset)
		switch r.URL.Path {
		case "/repos/" + releaseRepo + "/releases/latest":
			json.NewEncoder(rw).Encode(map[string]any{
				"tag_name": tag,
				"body":     "notes here",
				"html_url": srv.URL + "/" + releaseRepo + "/releases/tag/" + tag,
				"assets": []map[string]any{{
					"name":                 asset,
					"size":                 len(body),
					"url":                  srv.URL + "/repos/" + releaseRepo + "/releases/assets/1",
					"browser_download_url": srv.URL + dl,
					"digest":               "sha256:" + digest,
				}},
			})
		case dl:
			rw.Write(body)
		default:
			http.NotFound(rw, r)
		}
	}))
	t.Cleanup(srv.Close)

	oldWeb, oldAPI, oldFeed := githubWeb, githubAPI, siteFeed
	githubWeb, githubAPI, siteFeed = srv.URL, srv.URL, ""
	t.Cleanup(func() { githubWeb, githubAPI, siteFeed = oldWeb, oldAPI, oldFeed })
	t.Setenv("MAGPIE_UPDATE_FEED", "")
	sourceFor(t, "")
	stableFor(t, "")

	rel, err := Latest(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if rel.Version != "0.0.3" || rel.Notes != "notes here" {
		t.Fatalf("release %+v", rel)
	}
	a, ok := rel.Assets[asset]
	if !ok || a.SHA256 != digest || a.Size != int64(len(body)) {
		t.Fatalf("asset %+v", a)
	}
	path := filepath.Join(t.TempDir(), asset)
	if err := download(context.Background(), a, path); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != string(body) {
		t.Fatalf("downloaded %q", got)
	}
}
