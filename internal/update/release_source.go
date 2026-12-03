package update

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	defaultReleaseDirectAPIURL = "https://api.github.com/repos/" + releaseRepoOwner + "/" + releaseRepoName + "/releases/latest"
	defaultReleaseLatestURL    = "https://github.com/" + releaseRepoOwner + "/" + releaseRepoName + "/releases/latest"
	defaultDownloadBaseURL     = "https://github.com/" + releaseRepoOwner + "/" + releaseRepoName + "/releases/download"
	perSourceCheckTimeout      = 10 * time.Second
	maxReleaseResponseBytes    = 1 << 20  // 1 MiB
	maxChecksumFileBytes       = 64 << 10 // 64 KiB
	sha256SumsAssetName        = "SHA256SUMS.txt"
)

type githubReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
	Digest             string `json:"digest"`
}

type githubReleasePayload struct {
	TagName    string               `json:"tag_name"`
	HTMLURL    string               `json:"html_url"`
	Draft      bool                 `json:"draft"`
	Prerelease bool                 `json:"prerelease"`
	Assets     []githubReleaseAsset `json:"assets"`
}

func (c *Checker) fetchReleaseFrom(parentCtx context.Context, endpoint, currentVersion string) (ReleaseInfo, error) {
	ctx, cancel := context.WithTimeout(parentCtx, perSourceCheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ReleaseInfo{}, ErrCheckUpdateFailed
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", fmt.Sprintf("LibriKit/%s", currentVersion))

	resp, err := c.safeHTTPClient(0).Do(req)
	if err != nil {
		if parentCtx.Err() != nil {
			return ReleaseInfo{}, parentCtx.Err()
		}
		return ReleaseInfo{}, ErrCheckUpdateFailed
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ReleaseInfo{}, ErrNoPublishedRelease
	}
	if resp.StatusCode != http.StatusOK {
		return ReleaseInfo{}, ErrCheckUpdateFailed
	}

	var payload githubReleasePayload
	if err := json.UnmarshalRead(io.LimitReader(resp.Body, maxReleaseResponseBytes), &payload); err != nil {
		return ReleaseInfo{}, ErrInvalidReleaseInfo
	}

	tag := strings.TrimSpace(payload.TagName)
	latest := strings.TrimPrefix(tag, "v")
	releaseURL := strings.TrimSpace(payload.HTMLURL)
	if tag == "" || latest == "" || payload.Draft || payload.Prerelease || !c.effectiveReleaseURLValidator()(releaseURL, tag) {
		return ReleaseInfo{}, ErrInvalidReleaseInfo
	}
	if _, ok := parseVersionParts(latest); !ok {
		return ReleaseInfo{}, ErrInvalidReleaseInfo
	}

	hasUpdate := IsNewerVersion(currentVersion, latest)
	info := ReleaseInfo{
		CurrentVersion: currentVersion,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		ReleaseURL:     releaseURL,
	}

	if matched, ok := c.resolvePlatformAsset(parentCtx, tag, latest, payload.Assets); ok {
		info.AssetName = matched.Name
		info.AssetURL = matched.BrowserDownloadURL
		info.AssetSize = matched.Size
		info.AssetSHA256 = matched.Digest
		info.CanSelfUpdate = hasUpdate && c.installMode != InstallModeUnsupported && info.AssetSHA256 != ""
	} else if err := parentCtx.Err(); err != nil {
		return ReleaseInfo{}, err
	}

	return info, nil
}

func (c *Checker) resolvePlatformAsset(ctx context.Context, tag, latest string, assets []githubReleaseAsset) (githubReleaseAsset, bool) {
	candidates := ExpectedAssetNames(latest, c.goos, c.goarch, c.installMode)
	if len(candidates) == 0 || len(assets) == 0 {
		return githubReleaseAsset{}, false
	}

	validateURL := c.effectiveAssetURLValidator()

	byName := make(map[string]githubReleaseAsset, len(assets))
	for _, a := range assets {
		name := strings.TrimSpace(a.Name)
		dlURL := strings.TrimSpace(a.BrowserDownloadURL)
		if name == "" || dlURL == "" {
			continue
		}
		a.Name = name
		a.BrowserDownloadURL = dlURL
		byName[name] = a
	}

	// SHA256SUMS.txt 仅从官方直连地址惰性拉取至多一次，跨多个候选包复用结果。
	var (
		sumsFetched bool
		sumsText    string
		sumsOK      bool
	)
	sumsAsset, hasSums := byName[sha256SumsAssetName]
	hasValidSums := hasSums && validateURL(sumsAsset.BrowserDownloadURL, tag, sha256SumsAssetName)

	for _, candidate := range candidates {
		asset, exists := byName[candidate]
		if !exists || !validateURL(asset.BrowserDownloadURL, tag, asset.Name) {
			continue
		}
		if sum, ok := ParseSHA256Digest(asset.Digest); ok {
			asset.Digest = sum
			return asset, true
		}
		if hasValidSums {
			if !sumsFetched {
				sumsFetched = true
				if body, ok := c.fetchSmallTextAsset(ctx, sumsAsset.BrowserDownloadURL); ok {
					sumsText = string(body)
					sumsOK = true
				}
			}
			if sumsOK {
				if sum, ok := ParseSHA256Sums(sumsText, asset.Name); ok {
					asset.Digest = sum
					return asset, true
				}
			}
		}
	}
	return githubReleaseAsset{}, false
}

func (c *Checker) fetchSmallTextAsset(parentCtx context.Context, directURL string) ([]byte, bool) {
	ctx, cancel := context.WithTimeout(parentCtx, perSourceCheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, directURL, nil)
	if err != nil {
		return nil, false
	}
	req.Header.Set("User-Agent", fmt.Sprintf("LibriKit/%s", strings.TrimPrefix(strings.TrimSpace(c.version), "v")))

	resp, err := c.safeHTTPClient(0).Do(req)
	if err != nil {
		return nil, false
	}
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxChecksumFileBytes+1))
	_ = resp.Body.Close()
	if readErr != nil || len(body) > maxChecksumFileBytes || resp.StatusCode != http.StatusOK {
		return nil, false
	}
	return body, true
}

// fetchLatestViaRedirect 在官方 GitHub REST API 遭遇未认证限流（403）或临时故障时，
// 降级请求官方 releases/latest 跳转链接获取最新正式标签，并直连官方 SHA256SUMS.txt 解析摘要。
func (c *Checker) fetchLatestViaRedirect(parentCtx context.Context, currentVersion string) (ReleaseInfo, error) {
	latestURL := c.effectiveReleaseLatestURL()
	if latestURL == "" {
		return ReleaseInfo{}, ErrCheckUpdateFailed
	}

	ctx, cancel := context.WithTimeout(parentCtx, perSourceCheckTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, latestURL, nil)
	if err != nil {
		return ReleaseInfo{}, ErrCheckUpdateFailed
	}
	req.Header.Set("User-Agent", fmt.Sprintf("LibriKit/%s", currentVersion))

	client := c.safeHTTPClient(0)
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	resp, err := client.Do(req)
	if err != nil {
		if parentCtx.Err() != nil {
			return ReleaseInfo{}, parentCtx.Err()
		}
		return ReleaseInfo{}, ErrCheckUpdateFailed
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return ReleaseInfo{}, ErrNoPublishedRelease
	}
	switch resp.StatusCode {
	case http.StatusMovedPermanently,
		http.StatusFound,
		http.StatusSeeOther,
		http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect:
	default:
		return ReleaseInfo{}, ErrCheckUpdateFailed
	}

	loc := strings.TrimSpace(resp.Header.Get("Location"))
	if loc == "" {
		return ReleaseInfo{}, ErrInvalidReleaseInfo
	}
	finalURL, err := req.URL.Parse(loc)
	if err != nil {
		return ReleaseInfo{}, ErrInvalidReleaseInfo
	}
	if strings.EqualFold(req.URL.Scheme, "https") && !strings.EqualFold(finalURL.Scheme, "https") {
		return ReleaseInfo{}, ErrInvalidReleaseInfo
	}

	tag, hasTag := extractTagFromReleaseURL(finalURL)
	if !hasTag {
		// 仓库尚未发布任何正式 Release 时，GitHub 会将 /releases/latest 同源同仓库重定向回 /releases。
		expectedReleasesPath := strings.TrimSuffix(strings.TrimRight(req.URL.Path, "/"), "/latest")
		if strings.EqualFold(finalURL.Host, req.URL.Host) &&
			strings.HasSuffix(expectedReleasesPath, "/releases") &&
			strings.TrimRight(finalURL.Path, "/") == expectedReleasesPath {
			return ReleaseInfo{}, ErrNoPublishedRelease
		}
		return ReleaseInfo{}, ErrInvalidReleaseInfo
	}

	latest := strings.TrimPrefix(strings.TrimSpace(tag), "v")
	releaseURL := finalURL.String()
	if tag == "" || latest == "" || hasPrereleaseSuffix(latest) || !c.effectiveReleaseURLValidator()(releaseURL, tag) {
		return ReleaseInfo{}, ErrInvalidReleaseInfo
	}
	if _, ok := parseVersionParts(latest); !ok {
		return ReleaseInfo{}, ErrInvalidReleaseInfo
	}

	hasUpdate := IsNewerVersion(currentVersion, latest)
	info := ReleaseInfo{
		CurrentVersion: currentVersion,
		LatestVersion:  latest,
		HasUpdate:      hasUpdate,
		ReleaseURL:     releaseURL,
	}

	candidates := ExpectedAssetNames(latest, c.goos, c.goarch, c.installMode)
	if len(candidates) == 0 {
		return info, nil
	}

	dlBase := strings.TrimRight(c.effectiveDownloadBaseURL(), "/")
	sumsURL := dlBase + "/" + tag + "/" + sha256SumsAssetName
	validateURL := c.effectiveAssetURLValidator()
	if !validateURL(sumsURL, tag, sha256SumsAssetName) {
		return info, nil
	}
	sumsBody, ok := c.fetchSmallTextAsset(parentCtx, sumsURL)
	if !ok {
		if err := parentCtx.Err(); err != nil {
			return ReleaseInfo{}, err
		}
		return info, nil
	}
	sumsText := string(sumsBody)
	for _, candidate := range candidates {
		assetURL := dlBase + "/" + tag + "/" + candidate
		if !validateURL(assetURL, tag, candidate) {
			continue
		}
		if sum, found := ParseSHA256Sums(sumsText, candidate); found {
			info.AssetName = candidate
			info.AssetURL = assetURL
			info.AssetSHA256 = sum
			info.CanSelfUpdate = hasUpdate && c.installMode != InstallModeUnsupported && sum != ""
			slog.Info("update.resolved_via_redirect", "component", "update", "latest", latest, "asset", candidate)
			break
		}
	}
	return info, nil
}

func extractTagFromReleaseURL(u *url.URL) (string, bool) {
	if u == nil {
		return "", false
	}
	segments := strings.Split(strings.Trim(u.EscapedPath(), "/"), "/")
	if len(segments) < 3 {
		return "", false
	}
	if segments[len(segments)-3] != "releases" || segments[len(segments)-2] != "tag" {
		return "", false
	}
	tag := strings.TrimSpace(segments[len(segments)-1])
	if !isSafePathToken(tag) {
		return "", false
	}
	return tag, true
}

func (c *Checker) candidateDownloadURLs(directURL string) []string {
	prefix := strings.TrimSpace(c.proxyPrefix)
	if prefix == "" {
		return []string{directURL}
	}
	if prefix == defaultProxyPrefix && !strings.HasPrefix(directURL, "https://github.com/") {
		return []string{directURL}
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return []string{prefix + directURL, directURL}
}
