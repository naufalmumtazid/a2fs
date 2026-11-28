package downloader

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ErrNotFound means IDX answered 404: the file does not exist (not published).
var ErrNotFound = errors.New("not found on IDX (HTTP 404)")

// FetchBytes downloads any file through the same browser-verified session as
// FetchZip (used for the IDX taxonomy linkbases). On a 403 or 429 it refreshes
// the cookies once and retries.
func (f *CookieFetcher) FetchBytes(ctx context.Context, targetURL string) ([]byte, error) {
	// Cloudflare cookies are Secure: always use https. IDX taxonomy hrefs are http://.
	if strings.HasPrefix(targetURL, "http://") {
		targetURL = "https://" + strings.TrimPrefix(targetURL, "http://")
	}

	var lastErr error
	for attempt := 0; attempt < maxBlockedRetry; attempt++ {
		client, ua, gen, err := f.snapshot(ctx)
		if err != nil {
			return nil, err
		}
		if err := f.waitForRequestSlot(ctx); err != nil {
			return nil, err
		}

		body, status, err := getBytes(ctx, client, ua, targetURL)
		if status == 0 || !isBytesBlockedStatus(status) {
			return body, err
		}
		lastErr = err

		if rerr := f.refreshIfStale(ctx, gen); rerr != nil {
			return nil, fmt.Errorf("refresh cookies after blocked response: %w", rerr)
		}
		if waitErr := waitContext(ctx, time.Duration(attempt+1)*10*time.Second); waitErr != nil {
			return nil, waitErr
		}
	}
	body, status, browserErr := f.fetchBytesInBrowser(ctx, targetURL)
	if browserErr == nil {
		if strings.HasPrefix(strings.ToLower(http.DetectContentType(body)), "text/html") {
			return nil, fmt.Errorf("fallback browser returned HTML: %q", snippet(body, 200))
		}
		return body, nil
	}
	return nil, fmt.Errorf("IDX blocked download after %d attempts: %v; browser fallback: status=%d: %w", maxBlockedRetry, lastErr, status, browserErr)
}

// getBytes does one HTTP attempt and returns the status (0 if none).
// A 200 answer with an HTML page is treated as a block (403) so the caller refreshes.
func getBytes(ctx context.Context, client *http.Client, ua, targetURL string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", idxHome)
	req.Header.Set("Accept", "*/*")
	req.Header.Set("Accept-Language", "id-ID,id;q=0.9,en;q=0.8")

	resp, err := client.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBodyBytes))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("read body: %w", err)
	}

	if resp.StatusCode == http.StatusNotFound {
		return nil, resp.StatusCode, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("unexpected response: status=%d body=%q",
			resp.StatusCode, snippet(body, 200))
	}
	if strings.HasPrefix(strings.ToLower(resp.Header.Get("Content-Type")), "text/html") {
		return nil, http.StatusForbidden, fmt.Errorf("got an HTML page (challenge?): body=%q", snippet(body, 200))
	}
	return body, resp.StatusCode, nil
}

// isBytesBlockedStatus reports whether the HTTP status code indicates a blocked request
// that might be resolved by refreshing cookies and retrying.
func isBytesBlockedStatus(status int) bool {
	return status == http.StatusForbidden || status == http.StatusTooManyRequests
}
