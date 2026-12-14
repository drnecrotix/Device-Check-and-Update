package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const appVersion = "0.13.0"
const releaseRepo = "drnecrotix/Device-Check-and-Update"
const releaseHome = "https://github.com/" + releaseRepo + "/releases"
const latestAPI = "https://api.github.com/repos/" + releaseRepo + "/releases/latest"
const maxReleaseBytes = 32 << 20

var releaseTag = regexp.MustCompile(`^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})(\.(0|[1-9][0-9]{0,5}))?$`)
var releaseDigest = regexp.MustCompile(`^sha256:[a-f0-9]{64}$`)

type ghAsset struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}
type ghRelease struct {
	Tag        string    `json:"tag_name"`
	Draft      bool      `json:"draft"`
	Prerelease bool      `json:"prerelease"`
	Assets     []ghAsset `json:"assets"`
}
type releaseInfo struct {
	Current, Latest, URL, State string
	Asset                       ghAsset `json:"-"`
}
type releaseClient struct {
	client   *http.Client
	endpoint string
}

func parseVersion(tag string) (result [3]int, ok bool) {
	if !releaseTag.MatchString(tag) {
		return result, false
	}
	for i, p := range strings.Split(tag[1:], ".") {
		result[i], _ = strconv.Atoi(p)
	}
	return result, true
}
func versionNewer(tag, current string) bool {
	a, ok := parseVersion(tag)
	b, valid := parseVersion("v" + current)
	if !ok || !valid {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
func releaseFilename(tag string) string {
	return "Device-Check-and-Update-" + tag[1:] + "-windows-x64.zip"
}
func releaseDownloadURL(tag string) string {
	return releaseHome + "/download/" + tag + "/" + releaseFilename(tag)
}

func (c releaseClient) get(ctx context.Context, address, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("User-Agent", "Device-Check-and-Update/"+appVersion)
	return c.client.Do(req)
}

func (c releaseClient) check(ctx context.Context) (releaseInfo, error) {
	result := releaseInfo{Current: appVersion, URL: releaseHome, State: "unpublished"}
	r, e := c.get(ctx, c.endpoint, "application/vnd.github+json")
	if e != nil {
		return result, fmt.Errorf("Не успях да се свържа с GitHub. Опитай пак.")
	}
	defer r.Body.Close()
	switch r.StatusCode {
	case 404:
		return result, nil
	case 403, 429:
		return result, fmt.Errorf("GitHub временно ограничи проверката. Опитай по-късно.")
	case 200:
	default:
		return result, fmt.Errorf("GitHub върна грешка при проверката (%d).", r.StatusCode)
	}
	var rel ghRelease
	buf, err := io.ReadAll(io.LimitReader(r.Body, (1<<20)+1))
	if err != nil || len(buf) > 1<<20 || json.Unmarshal(buf, &rel) != nil {
		return result, fmt.Errorf("Не успях да прочета версията от GitHub.")
	}
	if _, ok := parseVersion(rel.Tag); !ok || rel.Draft || rel.Prerelease {
		return result, nil
	}
	result.Latest = rel.Tag[1:]
	result.URL = releaseHome + "/tag/" + rel.Tag
	result.State = "current"
	if !versionNewer(rel.Tag, appVersion) {
		return result, nil
	}
	result.State = "no-asset"
	for _, a := range rel.Assets {
		if a.Name == releaseFilename(rel.Tag) && a.URL == releaseDownloadURL(rel.Tag) && a.State == "uploaded" && a.Size > 0 && a.Size <= maxReleaseBytes && releaseDigest.MatchString(a.Digest) {
			result.Asset = a
			result.State = "available"
			break
		}
	}
	return result, nil
}

func (c releaseClient) download(ctx context.Context, info releaseInfo) ([]byte, error) {
	a := info.Asset
	tag := "v" + info.Latest
	_, tagOK := parseVersion(tag)
	if !tagOK || a.URL != releaseDownloadURL(tag) || a.Name != releaseFilename(tag) || !releaseDigest.MatchString(a.Digest) || a.Size < 1 || a.Size > maxReleaseBytes {
		return nil, fmt.Errorf("Няма потвърден пакет за сваляне.")
	}
	r, err := c.get(ctx, a.URL, "application/octet-stream")
	if err != nil {
		return nil, fmt.Errorf("Свалянето от GitHub прекъсна. Опитай отново.")
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		return nil, fmt.Errorf("GitHub не предостави пакета (%d).", r.StatusCode)
	}
	buf, err := io.ReadAll(io.LimitReader(r.Body, a.Size+1))
	if err != nil || int64(len(buf)) != a.Size {
		return nil, fmt.Errorf("Размерът не съвпада. Файлът не беше запазен.")
	}
	hash := sha256.Sum256(buf)
	if "sha256:"+hex.EncodeToString(hash[:]) != a.Digest {
		return nil, fmt.Errorf("Проверката SHA-256 не мина. Файлът не беше запазен.")
	}
	return buf, nil
}

func githubRedirect(req *http.Request, via []*http.Request) error {
	host := req.URL.Host
	if req.URL.Scheme != "https" || req.URL.User != nil || len(via) > 4 || (host != "github.com" && host != "release-assets.githubusercontent.com" && host != "objects.githubusercontent.com") {
		return http.ErrUseLastResponse
	}
	return nil
}

func (a *app) serveAppRelease(w http.ResponseWriter, r *http.Request) {
	if !a.releaseBusy.CompareAndSwap(false, true) {
		http.Error(w, "Вече има започната проверка или сваляне.", 409)
		return
	}
	defer a.releaseBusy.Store(false)
	c := releaseClient{&http.Client{Timeout: 45 * time.Second, CheckRedirect: githubRedirect}, latestAPI}
	info, err := c.check(r.Context())
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	if r.URL.Path == "/api/app-release" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		json.NewEncoder(w).Encode(info)
		return
	}
	tag := "v" + r.URL.Query().Get("version")
	if info.State != "available" || tag != "v"+info.Latest {
		http.Error(w, "Версията се промени или пакетът още не е готов. Провери отново.", 409)
		return
	}
	buf, err := c.download(r.Context(), info)
	if err != nil {
		http.Error(w, err.Error(), 502)
		return
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+info.Asset.Name+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(buf)))
	w.Write(buf)
}
