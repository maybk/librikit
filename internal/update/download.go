package update

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
)

const (
	maxUpdateArchiveBytes = 300 << 20 // 300 MiB
	downloadTimeout       = 10 * time.Minute
	progressReportMinGap  = 80 * time.Millisecond
)

func verifyFileSHA256(filePath, expectedSum string) error {
	actualSum, err := fileSHA256Hex(filePath)
	if err != nil {
		return err
	}
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(actualSum)), []byte(strings.ToLower(expectedSum))) != 1 {
		return fmt.Errorf("%w: expected %s got %s", ErrChecksumMismatch, strings.ToLower(expectedSum), strings.ToLower(actualSum))
	}
	return nil
}

func (c *Checker) downloadAndVerify(
	parentCtx context.Context,
	info ReleaseInfo,
	expectedSum string,
	destPath string,
	report ProgressFunc,
) (int64, error) {
	urls := c.candidateDownloadURLs(info.AssetURL)
	var lastErr error
	var checksumErr error
	for idx, endpoint := range urls {
		if err := parentCtx.Err(); err != nil {
			return 0, err
		}
		downloaded, err := c.downloadFromEndpoint(parentCtx, endpoint, info, expectedSum, destPath, report)
		if err == nil {
			slog.Info("update.package_verified", "component", "update", "attempt", idx+1, "total_sources", len(urls), "direct", endpoint == info.AssetURL)
			return downloaded, nil
		}
		if errors.Is(err, context.Canceled) {
			_ = os.Remove(destPath)
			slog.Info("update.download_cancelled", "component", "update", "attempt", idx+1, "direct", endpoint == info.AssetURL)
			return 0, err
		}
		slog.Warn("update.source_failed", "component", "update", "attempt", idx+1, "total_sources", len(urls), "direct", endpoint == info.AssetURL, "error", err)
		if errors.Is(err, ErrChecksumMismatch) {
			_ = os.Remove(destPath)
			checksumErr = err
			// 仅当官方直连源校验失败时立即中止；若第三方加速镜像内容不匹配，自动降级回退至官方直连源重试。
			if endpoint == info.AssetURL {
				return 0, err
			}
			lastErr = err
			continue
		}
		lastErr = err
	}
	if lastErr != nil && (errors.Is(lastErr, context.Canceled) || errors.Is(lastErr, context.DeadlineExceeded)) {
		return 0, lastErr
	}
	if checksumErr != nil {
		return 0, checksumErr
	}
	if lastErr != nil && errors.Is(lastErr, ErrDownloadUpdate) {
		return 0, lastErr
	}
	return 0, ErrDownloadUpdate
}

func (c *Checker) downloadFromEndpoint(
	parentCtx context.Context,
	endpoint string,
	info ReleaseInfo,
	expectedSum string,
	destPath string,
	report ProgressFunc,
) (int64, error) {
	if report == nil {
		report = func(Progress) {}
	}
	ctx, cancel := context.WithTimeout(parentCtx, downloadTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, fmt.Errorf("%w: build request: %w", ErrDownloadUpdate, err)
	}
	req.Header.Set("User-Agent", fmt.Sprintf("LibriKit/%s", info.CurrentVersion))

	resp, err := c.safeHTTPClient(downloadTimeout).Do(req)
	if err != nil {
		if parentCtx.Err() != nil {
			return 0, parentCtx.Err()
		}
		return 0, fmt.Errorf("%w: http request: %w", ErrDownloadUpdate, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("%w: unexpected HTTP status %d", ErrDownloadUpdate, resp.StatusCode)
	}

	totalBytes := resp.ContentLength
	if totalBytes <= 0 {
		totalBytes = info.AssetSize
	}
	if totalBytes > maxUpdateArchiveBytes {
		return 0, fmt.Errorf("%w: archive size %d exceeds limit", ErrDownloadUpdate, totalBytes)
	}

	outFile, err := os.OpenFile(destPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, fmt.Errorf("%w: open temp file: %w", ErrDownloadUpdate, err)
	}
	outFileClosed := false
	defer func() {
		if !outFileClosed {
			_ = outFile.Close()
		}
	}()

	report(Progress{
		Stage:           StageDownloading,
		DownloadedBytes: 0,
		TotalBytes:      totalBytes,
		Percent:         0,
	})

	hasher := sha256.New()
	writer := io.MultiWriter(outFile, hasher)
	limited := io.LimitReader(resp.Body, maxUpdateArchiveBytes+1)

	buf := make([]byte, 32*1024)
	var downloaded int64
	var lastReportBytes int64 = -1
	var lastReportTime time.Time

	for {
		n, readErr := limited.Read(buf)
		if n > 0 {
			downloaded += int64(n)
			if downloaded > maxUpdateArchiveBytes {
				return 0, fmt.Errorf("%w: downloaded bytes exceed limit", ErrDownloadUpdate)
			}
			if _, wErr := writer.Write(buf[:n]); wErr != nil {
				return 0, fmt.Errorf("%w: write archive: %w", ErrDownloadUpdate, wErr)
			}
			pct := 0
			if totalBytes > 0 {
				pct = min(int(downloaded*100/totalBytes), 100)
			}
			now := time.Now()
			if downloaded != lastReportBytes && (pct == 100 || now.Sub(lastReportTime) >= progressReportMinGap) {
				lastReportBytes = downloaded
				lastReportTime = now
				report(Progress{
					Stage:           StageDownloading,
					DownloadedBytes: downloaded,
					TotalBytes:      totalBytes,
					Percent:         pct,
				})
			}
		}
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			if parentCtx.Err() != nil {
				return 0, parentCtx.Err()
			}
			return 0, fmt.Errorf("%w: read body: %w", ErrDownloadUpdate, readErr)
		}
	}

	outFileClosed = true
	if err := outFile.Close(); err != nil {
		return 0, fmt.Errorf("%w: close archive: %w", ErrDownloadUpdate, err)
	}

	finalTotal := max(totalBytes, downloaded)
	report(Progress{
		Stage:           StageVerifying,
		DownloadedBytes: downloaded,
		TotalBytes:      finalTotal,
		Percent:         100,
	})

	actualSum := hex.EncodeToString(hasher.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(strings.ToLower(actualSum)), []byte(strings.ToLower(expectedSum))) != 1 {
		_ = os.Remove(destPath)
		return 0, fmt.Errorf("%w: expected %s got %s", ErrChecksumMismatch, strings.ToLower(expectedSum), strings.ToLower(actualSum))
	}
	return downloaded, nil
}
