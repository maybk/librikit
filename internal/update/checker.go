// Package update 提供官方 GitHub 版本元数据与 SHA-256 校验检查、镜像加速下载回退、发布地址白名单校验、三端原地自更新与语义化版本比较。
package update

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	"librikit/internal/apperr"
)

func safeRedirectPolicy(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("stopped after 5 redirects")
	}
	if len(via) > 0 && strings.EqualFold(via[len(via)-1].URL.Scheme, "https") && !strings.EqualFold(req.URL.Scheme, "https") {
		return errors.New("refused insecure https to http redirect")
	}
	return nil
}

const (
	releaseRepoOwner           = "maybk"
	releaseRepoName            = "librikit"
	defaultProxyPrefix         = "https://gh-proxy.com/"
	defaultReleaseDirectAPIURL = "https://api.github.com/repos/" + releaseRepoOwner + "/" + releaseRepoName + "/releases/latest"
	perSourceCheckTimeout      = 6 * time.Second
	maxReleaseResponseBytes    = 1 << 20 // 1 MiB
	sha256SumsAssetName        = "SHA256SUMS.txt"
)

var (
	ErrEmptyCurrentVersion = apperr.New(apperr.CodeUpdateCheckFailed, "current application version is empty")
	ErrNoPublishedRelease  = apperr.NewWithReason(apperr.CodeUpdateCheckFailed, apperr.ReasonUpdateNoRelease, "no published releases found")
	ErrInvalidReleaseInfo  = apperr.NewWithReason(apperr.CodeUpdateCheckFailed, apperr.ReasonUpdateInvalidVersion, "invalid release metadata format")
	ErrCheckUpdateFailed   = apperr.New(apperr.CodeUpdateCheckFailed, "failed to check for updates")
	ErrUpdateInProgress    = apperr.New(apperr.CodeUpdateBusy, "update is already in progress")
	ErrUpdateCancelled     = apperr.New(apperr.CodeUpdateCancelled, "update download cancelled")
	ErrUpdateNotReady      = apperr.NewWithReason(apperr.CodeUpdateInstallFailed, apperr.ReasonUpdateNotReady, "update package is not downloaded yet")
	ErrSelfUpdateNotReady  = apperr.New(apperr.CodeUpdateUnsupported, "in-place self-update is not supported on this platform or package")
	ErrDownloadUpdate      = apperr.New(apperr.CodeUpdateDownloadFailed, "failed to download update package")
	ErrChecksumMismatch    = apperr.New(apperr.CodeUpdateVerifyFailed, "update package SHA-256 checksum mismatch")
)

// ReleaseInfo 表示版本更新检查结果。
type ReleaseInfo struct {
	CurrentVersion     string `json:"currentVersion"`
	LatestVersion      string `json:"latestVersion"`
	HasUpdate          bool   `json:"hasUpdate"`
	NoPublishedRelease bool   `json:"noPublishedRelease,omitempty"`
	ReleaseURL         string `json:"releaseUrl,omitempty"`
	AssetName          string `json:"assetName,omitempty"`
	AssetURL           string `json:"assetUrl,omitempty"`
	AssetSize          int64  `json:"assetSize,omitempty,omitzero"`
	AssetSHA256        string `json:"assetSha256,omitempty"`
	CanSelfUpdate      bool   `json:"canSelfUpdate"`
}

type inFlightCheck struct {
	done chan struct{}
	info ReleaseInfo
	err  error
}

// Checker 负责向 GitHub Releases 查询最新正式版本、判断是否存在更新并驱动应用内自更新。
type Checker struct {
	version           string
	goos              string
	goarch            string
	proxyPrefix       string
	httpClient        *http.Client
	releaseURLs       []string
	applier           ApplierFunc
	assetURLValidator func(rawURL, tag, assetName string) bool
	preUpdateHook     func(context.Context) error
	progressListener  ProgressFunc
	restartHandler    func(restartFn func() error) error
	updateFinished    func(restarting bool)
	selfUpdateCapable bool

	mu             sync.Mutex
	revision       uint64
	stateListener  StateFunc
	inFlightCheck  *inFlightCheck
	updateDone     chan struct{}
	closing        bool
	installing     bool
	restarting     bool
	downloadCancel context.CancelFunc
	staged         *stagedUpdate
	cachedInfo     *ReleaseInfo
	activeInfo     *ReleaseInfo
	lastProgress   *Progress
	lastCheckErr   string
	hasChecked     bool
}

// NewChecker 创建版本更新检查器，版本元数据与校验和仅从官方 GitHub 获取。
func NewChecker(version string, opts ...Option) *Checker {
	c := &Checker{
		version:           version,
		goos:              runtime.GOOS,
		goarch:            runtime.GOARCH,
		proxyPrefix:       defaultProxyPrefix,
		httpClient:        &http.Client{Timeout: 10 * time.Second, CheckRedirect: safeRedirectPolicy},
		applier:           applyPlatformUpdate,
		assetURLValidator: IsValidAssetDownloadURL,
		selfUpdateCapable: true,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	return c
}

func (c *Checker) effectiveReleaseURLs() []string {
	if len(c.releaseURLs) > 0 {
		return c.releaseURLs
	}
	return []string{defaultReleaseDirectAPIURL}
}

// Check 检查最新正式版本并与当前版本比较；并发调用将复用同一次在途请求。
func (c *Checker) Check(ctx context.Context) (ReleaseInfo, error) {
	current := strings.TrimPrefix(strings.TrimSpace(c.version), "v")
	if current == "" {
		c.mu.Lock()
		c.lastCheckErr = ErrEmptyCurrentVersion.Error()
		snap, listener := c.commitStateLocked()
		c.mu.Unlock()
		dispatchState(snap, listener)
		return ReleaseInfo{}, ErrEmptyCurrentVersion
	}

	c.mu.Lock()
	if existing := c.inFlightCheck; existing != nil {
		c.mu.Unlock()
		select {
		case <-existing.done:
			return existing.info, existing.err
		case <-ctx.Done():
			return ReleaseInfo{}, ctx.Err()
		}
	}
	flight := &inFlightCheck{done: make(chan struct{})}
	c.inFlightCheck = flight
	c.lastCheckErr = ""
	startSnap, startListener := c.commitStateLocked()
	c.mu.Unlock()
	dispatchState(startSnap, startListener)

	urls := c.effectiveReleaseURLs()

	var (
		checkedInfo  ReleaseInfo
		checkErr     error
		allNoRelease = len(urls) > 0
	)
	for _, endpoint := range urls {
		if err := ctx.Err(); err != nil {
			checkErr = err
			allNoRelease = false
			break
		}
		info, err := c.fetchReleaseFrom(ctx, endpoint, current)
		if err == nil {
			checkedInfo = info
			checkErr = nil
			allNoRelease = false
			break
		}
		if !errors.Is(err, ErrNoPublishedRelease) {
			allNoRelease = false
		}
		checkErr = err
	}
	if checkErr != nil && allNoRelease && errors.Is(checkErr, ErrNoPublishedRelease) {
		checkedInfo = ReleaseInfo{
			CurrentVersion:     current,
			HasUpdate:          false,
			NoPublishedRelease: true,
		}
		checkErr = nil
	} else if checkErr == nil && !checkedInfo.NoPublishedRelease && checkedInfo.LatestVersion == "" {
		checkErr = ErrCheckUpdateFailed
	}

	var obsoleteTmpDir string
	c.mu.Lock()
	if c.inFlightCheck == flight {
		c.inFlightCheck = nil
	}
	if checkErr == nil {
		copied := checkedInfo
		c.cachedInfo = &copied
		c.hasChecked = true
		c.lastCheckErr = ""
		if c.updateDone == nil && c.staged != nil && !c.stagedMatchesLocked(checkedInfo) {
			obsoleteTmpDir = c.staged.tmpDir
			c.staged = nil
		}
	} else if !errors.Is(checkErr, context.Canceled) {
		c.lastCheckErr = checkErr.Error()
	}
	flight.info = checkedInfo
	flight.err = checkErr
	close(flight.done)
	endSnap, endListener := c.commitStateLocked()
	c.mu.Unlock()

	if obsoleteTmpDir != "" {
		_ = os.RemoveAll(obsoleteTmpDir)
	}
	dispatchState(endSnap, endListener)

	if checkErr != nil {
		return ReleaseInfo{}, checkErr
	}
	return checkedInfo, nil
}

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

func (c *Checker) safeHTTPClient(minTimeout time.Duration) *http.Client {
	base := c.httpClient
	if base == nil {
		base = http.DefaultClient
	}
	cloned := *base
	if cloned.CheckRedirect == nil {
		cloned.CheckRedirect = safeRedirectPolicy
	}
	if minTimeout > 0 && cloned.Timeout > 0 && cloned.Timeout < minTimeout {
		cloned.Timeout = minTimeout
	}
	return &cloned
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
	if tag == "" || latest == "" || payload.Draft || payload.Prerelease || !IsValidReleaseURL(releaseURL, tag) {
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
		info.CanSelfUpdate = hasUpdate && c.selfUpdateCapable && info.AssetSHA256 != ""
	}

	return info, nil
}
