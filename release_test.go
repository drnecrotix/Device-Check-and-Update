package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (fn roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return fn(req) }

func TestReleaseVersion(t *testing.T) {
	for _, test := range []struct {
		v, cur string
		newer  bool
	}{
		{"v0.13.1", "0.13.0", true}, {"v0.13", "0.13.0", false}, {"v1.0.0", "0.13.9", true},
		{"v0.9", "0.13.0", false}, {"v0.14-beta", "0.13.0", false}, {"v0.10", "0.9.9", true},
		{"v0.14.0/evil", "0.13.0", false}, {"v01.0.0", "0.13.0", false},
	} {
		if versionNewer(test.v, test.cur) != test.newer {
			t.Errorf("%+v", test)
		}
	}
}

func TestReleaseCheckAndVerifiedDownload(t *testing.T) {
	tag := "v0.14.0"
	content := "test fixture"
	a := ghAsset{releaseFilename(tag), "uploaded", releaseDownloadURL(tag), fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(content))), int64(len(content))}
	rel := ghRelease{Tag: tag, Assets: []ghAsset{a}}
	c := releaseClient{&http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		data := content
		if r.URL.String() == latestAPI {
			b, _ := json.Marshal(rel)
			data = string(b)
		}
		if r.URL.String() != latestAPI && r.URL.String() != releaseDownloadURL(tag) {
			t.Fatalf("unexpected request %s", r.URL)
		}
		if r.Header.Get("Authorization") != "" {
			t.Fatal("unexpected auth")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data)), Header: make(http.Header)}, nil
	})}, latestAPI}
	ctx := context.Background()
	info, e := c.check(ctx)
	if e != nil || info.State != "available" {
		t.Fatal(info, e)
	}
	if b, e := c.download(ctx, info); e != nil || string(b) != content {
		t.Fatal(e)
	}
	content = "forged bytes"
	if _, e := c.download(ctx, info); e == nil {
		t.Fatal("accepted altered content")
	}
	rel.Assets[0].URL = "https://attacker.example/" + a.Name
	if r, _ := c.check(ctx); r.State != "no-asset" {
		t.Fatal("accepted alternate host")
	}
	rel.Prerelease = true
	if r, _ := c.check(ctx); r.State != "unpublished" {
		t.Fatal("accepted prerelease")
	}
}

func TestReleaseRoutesRequireTokenAndPost(t *testing.T) {
	a := &app{token: "expected", host: "127.0.0.1:8080"}
	for _, path := range []string{"app-release", "app-release-download"} {
		for _, probe := range []struct {
			method, token, origin string
			code                  int
		}{{"GET", "expected", "", 405}, {"POST", "", "", 403}, {"POST", "expected", "https://bad.example", 403}} {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(probe.method, "http://"+a.host+"/api/"+path, nil)
			r.Header.Set("X-USB-Token", probe.token)
			r.Header.Set("Origin", probe.origin)
			a.ServeHTTP(w, r)
			if w.Code != probe.code {
				t.Fatal(path, w.Code, probe)
			}
		}
	}
}
