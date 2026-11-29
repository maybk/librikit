package update

import (
	"context"
	"io"
	"net/http"
	"strings"
)

func (c *Checker) resolvePlatformAsset(ctx context.Context, tag, latest string, assets []githubReleaseAsset) (githubReleaseAsset, bool) {
	candidates := ExpectedAssetNames(latest, c.goos, c.goarch)
	if len(candidates) == 0 || len(assets) == 0 {
		return githubReleaseAsset{}, false
	}

	validateURL := c.assetURLValidator
	if validateURL == nil {
		validateURL = IsValidAssetDownloadURL
	}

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

	for _, candidate := range candidates {
		asset, exists := byName[candidate]
		if !exists || !validateURL(asset.BrowserDownloadURL, tag, asset.Name) {
			continue
		}
		if sum, ok := ParseSHA256Digest(asset.Digest); ok {
			asset.Digest = sum
			return asset, true
		}
		// SHA256SUMS.txt 仅从官方直连地址获取，不经过第三方加速源。
		if sumsAsset, hasSums := byName[sha256SumsAssetName]; hasSums &&
			validateURL(sumsAsset.BrowserDownloadURL, tag, sha256SumsAssetName) {
			if sum, ok := c.fetchChecksumFromSumsAsset(ctx, sumsAsset.BrowserDownloadURL, asset.Name); ok {
				asset.Digest = sum
				return asset, true
			}
		}
	}
	return githubReleaseAsset{}, false
}

func (c *Checker) fetchChecksumFromSumsAsset(parentCtx context.Context, sumsURL, targetAsset string) (string, bool) {
	body, ok := c.fetchSmallTextAsset(parentCtx, []string{sumsURL})
	if !ok {
		return "", false
	}
	return ParseSHA256Sums(string(body), targetAsset)
}

func (c *Checker) fetchSmallTextAsset(parentCtx context.Context, urls []string) ([]byte, bool) {
	for _, u := range urls {
		ctx, cancel := context.WithTimeout(parentCtx, perSourceCheckTimeout)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			cancel()
			continue
		}
		resp, err := c.safeHTTPClient(0).Do(req)
		if err != nil {
			cancel()
			continue
		}
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, (64<<10)+1))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil || len(body) > 64<<10 || resp.StatusCode != http.StatusOK {
			continue
		}
		return body, true
	}
	return nil, false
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
