//go:build linux || darwin

package localengine

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OpenFabrica/Fabo/engine/internal/hostagent"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
)

func TestBuildMirrorServesExactImageAndScopesBlobs(t *testing.T) {
	digest := func(raw []byte) string { return fmt.Sprintf("sha256:%x", sha256.Sum256(raw)) }
	config := []byte(`{"architecture":"arm64","os":"linux"}`)
	layer := []byte("test layer bytes")
	file := filepath.Join(t.TempDir(), "layer")
	if err := os.WriteFile(file, layer, 0600); err != nil {
		t.Fatal(err)
	}
	image := Image{ID: digest(config), ConfigBlob: config, Layers: []hostagent.Layer{
		{Digest: digest(layer), MediaType: string(types.OCIUncompressedLayer), Path: file},
	}}
	e := &Engine{images: map[string]Image{"index.docker.io/library/mirror-fixture:dev": image}}
	m := &BuildMirror{token: "fixture-token", engine: func() *Engine { return e }}
	const route = "/v2/fixture-token/docker.io/library/mirror-fixture/"
	request := func(method, path, bytesRange string, want int) *httptest.ResponseRecorder {
		t.Helper()
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, path, nil)
		if bytesRange != "" {
			r.Header.Set("Range", bytesRange)
		}
		m.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: %d, want %d", method, path, w.Code, want)
		}
		return w
	}
	w := request(http.MethodGet, route+"manifests/dev?ns=docker.io", "", 200)
	var manifest v1.Manifest
	if err := json.Unmarshal(w.Body.Bytes(), &manifest); err != nil || manifest.Config.Digest.String() != image.ID ||
		len(manifest.Layers) != 1 || manifest.Layers[0].Digest.String() != digest(layer) || manifest.Layers[0].Size != int64(len(layer)) {
		t.Fatalf("unexpected manifest: %s (%v)", w.Body.String(), err)
	}
	manifestDigest := digest(w.Body.Bytes())
	if w.Header().Get("Docker-Content-Digest") != manifestDigest {
		t.Fatal("manifest digest header did not match the payload")
	}
	head := request(http.MethodHead, route+"manifests/"+manifestDigest, "", 200)
	if head.Body.Len() != 0 || head.Header().Get("Docker-Content-Digest") != manifestDigest {
		t.Fatal("manifest HEAD did not match the GET response")
	}
	if got := request(http.MethodGet, route+"blobs/"+image.ID, "", 200).Body.String(); got != string(config) {
		t.Fatalf("config bytes changed: %q", got)
	}
	if got := request(http.MethodGet, route+"blobs/"+digest(layer), "bytes=5-9", 206).Body.String(); got != "layer" {
		t.Fatalf("layer range: %q", got)
	}
	request(http.MethodGet, "/v2/wrong/docker.io/library/mirror-fixture/manifests/dev", "", 404)
	request(http.MethodGet, "/v2/fixture-token/docker.io/library/other/blobs/"+digest(layer), "", 404)
	request(http.MethodGet, route+"manifests/missing", "", 404)
	request(http.MethodPut, route+"manifests/dev", "", 405)
}

// A local arm64 python:3 answered a linux/amd64 build's tag request with
// its own manifest, and the first RUN failed with "Invalid ELF image for
// this architecture". The tag now lists the registry's other platforms.
func TestBuildMirrorListsOtherPlatformsOfPulledTag(t *testing.T) {
	upstream := httptest.NewServer(registry.New())
	defer upstream.Close()
	host := strings.TrimPrefix(upstream.URL, "http://")
	arm, err := random.Image(64, 1)
	if err != nil {
		t.Fatal(err)
	}
	amd, err := random.Image(64, 1)
	if err != nil {
		t.Fatal(err)
	}
	index := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{Add: arm, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64", Variant: "v8"}}},
		mutate.IndexAddendum{Add: amd, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "amd64"}}})
	tag, err := name.NewTag(host + "/fixture/app:dev")
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.WriteIndex(tag, index); err != nil {
		t.Fatal(err)
	}
	amdDigest, err := amd.Digest()
	if err != nil {
		t.Fatal(err)
	}
	config := []byte(`{"architecture":"arm64","os":"linux"}`)
	id := fmt.Sprintf("sha256:%x", sha256.Sum256(config))
	pulled := Image{ID: id, ConfigBlob: config, RepoDigest: tag.Context().Name() + "@" + id}
	built := Image{ID: id, ConfigBlob: config}
	e := &Engine{images: map[string]Image{tag.Name(): pulled, tag.Context().Name() + ":built": built}}
	m := &BuildMirror{token: "fixture-token", engine: func() *Engine { return e }}
	route := "/v2/fixture-token/" + host + "/fixture/app/manifests/"
	get := func(ref string) (*httptest.ResponseRecorder, v1.IndexManifest) {
		t.Helper()
		w := httptest.NewRecorder()
		m.ServeHTTP(w, httptest.NewRequest(http.MethodGet, route+ref, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s: %d", ref, w.Code)
		}
		var listed v1.IndexManifest
		_ = json.Unmarshal(w.Body.Bytes(), &listed)
		return w, listed
	}
	w, listed := get("dev")
	if w.Header().Get("Content-Type") != string(types.OCIImageIndex) || len(listed.Manifests) != 2 {
		t.Fatalf("tag of a multi-platform image: %s %s", w.Header().Get("Content-Type"), w.Body.String())
	}
	local, other := listed.Manifests[0], listed.Manifests[1]
	if local.Platform.Architecture != "arm64" || other.Platform.Architecture != "amd64" || other.Digest != amdDigest {
		t.Fatalf("index entries: %s", w.Body.String())
	}
	// The index and the local manifest are served by digest; the other
	// platform's manifest is not here, so BuildKit asks the registry.
	indexDigest := w.Header().Get("Docker-Content-Digest")
	if again, _ := get(indexDigest); again.Body.String() != w.Body.String() {
		t.Fatal("index by digest differs from the tag's")
	}
	if manifest, _ := get(local.Digest.String()); manifest.Header().Get("Content-Type") != string(types.OCIManifestSchema1) {
		t.Fatal("local manifest not served by digest")
	}
	miss := httptest.NewRecorder()
	m.ServeHTTP(miss, httptest.NewRequest(http.MethodGet, route+amdDigest.String(), nil))
	if miss.Code != http.StatusNotFound {
		t.Fatalf("other platform's manifest: %d", miss.Code)
	}
	// An image built here, and any image while the registry is away, is
	// answered with the local manifest as before.
	if w, _ := get("built"); w.Header().Get("Content-Type") != string(types.OCIManifestSchema1) {
		t.Fatalf("locally built tag: %s", w.Header().Get("Content-Type"))
	}
	upstream.Close()
	m.indexes = nil
	if w, _ := get("dev"); w.Header().Get("Content-Type") != string(types.OCIManifestSchema1) {
		t.Fatalf("tag with the registry away: %s", w.Header().Get("Content-Type"))
	}
}
