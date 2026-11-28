package downloader

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/launcher"
	"github.com/go-rod/rod/lib/proto"
)

const (
	idxHome         = "https://www.idx.co.id/"
	challengeWait   = 90 * time.Second
	maxBodyBytes    = 100 << 20
	downloadTimeout = 60 * time.Second
	minRequestGap   = 2 * time.Second
	maxBlockedRetry = 5
)

// CookieFetcher opens a real browser only to pass Cloudflare and collect
// cookies, then downloads everything with plain net/http (fast, concurrent).
// Cookies are refreshed on demand when IDX answers 403 or 429.
//
// Safe for concurrent use.
type CookieFetcher struct {
	headless bool

	mu          sync.Mutex // guards browser session fields
	requestMu   sync.Mutex // serializes request-start pacing
	lastRequest time.Time

	client     *http.Client
	userAgent  string
	generation int
}

func NewCookieFetcher(headless bool) *CookieFetcher {
	return &CookieFetcher{headless: headless}
}

// FetchZip downloads a ZIP, refreshing the browser session after repeated blocks.
func (f *CookieFetcher) FetchZip(ctx context.Context, targetURL string) (*zip.Reader, error) {
	var lastErr error
	for attempt := 0; attempt < maxBlockedRetry; attempt++ {
		client, ua, gen, err := f.snapshot(ctx)
		if err != nil {
			return nil, err
		}

		if err := f.waitForRequestSlot(ctx); err != nil {
			return nil, err
		}
		zr, status, err := fetchZip(ctx, client, ua, targetURL)
		if status == 0 || !isZipBlockedStatus(status) {
			return zr, err
		}
		lastErr = err

		if rerr := f.refreshIfStale(ctx, gen); rerr != nil {
			return nil, fmt.Errorf("refresh cookies after blocked response: %w", rerr)
		}
		if waitErr := waitContext(ctx, time.Duration(attempt+1)*10*time.Second); waitErr != nil {
			return nil, waitErr
		}
	}
	zr, browserErr := f.fetchZipInBrowser(ctx, targetURL)
	if browserErr == nil {
		return zr, nil
	}
	return nil, fmt.Errorf("IDX blocked download after %d attempts: %v; browser fallback: %w", maxBlockedRetry, lastErr, browserErr)
}

func isZipBlockedStatus(status int) bool {
	return status == http.StatusForbidden || status == http.StatusTooManyRequests
}

// snapshot returns the current client; the first call launches the browser.
func (f *CookieFetcher) snapshot(ctx context.Context) (*http.Client, string, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.client == nil {
		if err := f.refreshLocked(ctx); err != nil {
			return nil, "", 0, err
		}
	}
	return f.client, f.userAgent, f.generation, nil
}

// refreshIfStale refreshes only if nobody refreshed since the caller's snapshot.
func (f *CookieFetcher) refreshIfStale(ctx context.Context, seenGen int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.generation != seenGen {
		return nil // another worker already refreshed
	}
	return f.refreshLocked(ctx)
}

// refreshLocked launches the browser, passes the challenge, harvests cookies.
// Caller must hold f.mu.
func (f *CookieFetcher) refreshLocked(ctx context.Context) error {
	l := launcher.New().Headless(f.headless)
	controlURL, err := l.Launch()
	if err != nil {
		return fmt.Errorf("launch browser: %w", err)
	}
	defer l.Cleanup() // kill the process, remove the temp profile

	browser := rod.New().ControlURL(controlURL).NoDefaultDevice().Context(ctx)
	if err := browser.Connect(); err != nil {
		return fmt.Errorf("connect browser: %w", err)
	}
	defer browser.Close()

	page, err := browser.Page(proto.TargetCreateTarget{URL: idxHome})
	if err != nil {
		return fmt.Errorf("open %s: %w", idxHome, err)
	}
	if err := page.WaitLoad(); err != nil {
		return fmt.Errorf("wait load: %w", err)
	}

	// Wait until the challenge is gone and Cloudflare has issued a clearance cookie.
	deadline := time.Now().Add(challengeWait)
	for {
		res, titleErr := page.Eval(`() => document.title`)
		cookies, cookieErr := page.Cookies([]string{idxHome})
		hasClearance := false
		if cookieErr == nil {
			for _, c := range cookies {
				if c.Name == "cf_clearance" || c.Name == "__cf_bm" {
					hasClearance = true
					break
				}
			}
		}
		if titleErr == nil && cookieErr == nil && hasClearance {
			title := res.Value.String()
			if !strings.Contains(title, "Just a moment") {
				break
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("Cloudflare challenge not passed within %s", challengeWait)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
	time.Sleep(2 * time.Second) // let late cookies settle

	uaRes, err := page.Eval(`() => navigator.userAgent`)
	if err != nil {
		return fmt.Errorf("read user agent: %w", err)
	}
	ua := strings.ReplaceAll(uaRes.Value.String(), "HeadlessChrome", "Chrome")

	rodCookies, err := page.Cookies([]string{idxHome})
	if err != nil {
		return fmt.Errorf("read cookies: %w", err)
	}

	jar, err := cookiejar.New(nil)
	if err != nil {
		return err
	}
	u, _ := url.Parse(idxHome)
	cookies := make([]*http.Cookie, 0, len(rodCookies))
	for _, c := range rodCookies {
		cookies = append(cookies, &http.Cookie{
			Name:     c.Name,
			Value:    c.Value,
			Path:     c.Path,
			Secure:   c.Secure,
			HttpOnly: c.HTTPOnly,
		})
	}
	jar.SetCookies(u, cookies)

	f.client = &http.Client{Jar: jar, Timeout: downloadTimeout}
	f.userAgent = ua
	f.generation++
	return nil
}

// fetchZip does one HTTP attempt. It returns the HTTP status (0 if none)
// so the caller can decide whether to refresh cookies.
func fetchZip(ctx context.Context, client *http.Client, ua, targetURL string) (*zip.Reader, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("User-Agent", ua)
	req.Header.Set("Referer", idxHome)
	req.Header.Set("Accept", "application/zip,application/octet-stream,*/*;q=0.8")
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
		return nil, resp.StatusCode, fmt.Errorf("unexpected response: status=%d server=%q body=%q",
			resp.StatusCode, resp.Header.Get("Server"), snippet(body, 200))
	}
	if !bytes.HasPrefix(body, []byte("PK\x03\x04")) {
		// 200 but HTML: treat like a block so the caller refreshes cookies.
		return nil, http.StatusForbidden, fmt.Errorf("not a ZIP (challenge page?): body=%q", snippet(body, 200))
	}

	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return nil, resp.StatusCode, fmt.Errorf("parse zip (%d bytes): %w", len(body), err)
	}
	return zr, resp.StatusCode, nil
}

func snippet(b []byte, n int) string {
	if len(b) > n {
		b = b[:n]
	}
	return strings.Join(strings.Fields(string(b)), " ")
}

func (f *CookieFetcher) waitForRequestSlot(ctx context.Context) error {
	f.requestMu.Lock()
	defer f.requestMu.Unlock()

	if !f.lastRequest.IsZero() {
		wait := minRequestGap - time.Since(f.lastRequest)
		if wait > 0 {
			if err := waitContext(ctx, wait); err != nil {
				return err
			}
		}
	}
	f.lastRequest = time.Now()
	return nil
}

func waitContext(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func (f *CookieFetcher) fetchBytesInBrowser(ctx context.Context, targetURL string) ([]byte, int, error) {
	l := launcher.New().Headless(f.headless)
	controlURL, err := l.Launch()
	if err != nil {
		return nil, 0, fmt.Errorf("launch fallback browser: %w", err)
	}
	defer l.Cleanup()

	browser := rod.New().ControlURL(controlURL).NoDefaultDevice().Context(ctx)
	if err := browser.Connect(); err != nil {
		return nil, 0, fmt.Errorf("connect fallback browser: %w", err)
	}
	defer browser.Close()

	page, err := browser.Page(proto.TargetCreateTarget{URL: idxHome})
	if err != nil {
		return nil, 0, err
	}
	if err := page.WaitLoad(); err != nil {
		return nil, 0, err
	}

	deadline := time.Now().Add(challengeWait)
	for {
		title, titleErr := page.Eval(`() => document.title`)
		if titleErr == nil && !strings.Contains(title.Value.String(), "Just a moment") {
			break
		}
		if time.Now().After(deadline) {
			return nil, 0, fmt.Errorf("fallback browser challenge not passed")
		}
		if err := waitContext(ctx, time.Second); err != nil {
			return nil, 0, err
		}
	}

	urlJSON, _ := json.Marshal(targetURL)
	res, err := page.Eval(`() => (async () => {
		const r = await fetch(` + string(urlJSON) + `, {credentials: 'include'});
		const buf = await r.arrayBuffer();
		const bytes = new Uint8Array(buf);
		let binary = '';
		for (let i = 0; i < bytes.length; i += 0x8000) {
			binary += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
		}
		return {status: r.status, base64: btoa(binary)};
	})()`)
	if err != nil {
		return nil, 0, fmt.Errorf("fallback browser fetch: %w", err)
	}

	status := int(res.Value.Get("status").Int())
	encoded := res.Value.Get("base64").String()
	body, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, status, fmt.Errorf("decode fallback response: %w", err)
	}
	if status == http.StatusNotFound {
		return nil, status, ErrNotFound
	}
	if status != http.StatusOK {
		return nil, status, fmt.Errorf("fallback browser response: status=%d body=%q", status, snippet(body, 200))
	}
	return body, status, nil
}

func (f *CookieFetcher) fetchZipInBrowser(ctx context.Context, targetURL string) (*zip.Reader, error) {
	body, status, err := f.fetchBytesInBrowser(ctx, targetURL)
	if err != nil {
		return nil, err
	}
	if status != http.StatusOK || !bytes.HasPrefix(body, []byte("PK\x03\x04")) {
		return nil, fmt.Errorf("fallback browser did not return a ZIP: status=%d body=%q", status, snippet(body, 200))
	}
	return zip.NewReader(bytes.NewReader(body), int64(len(body)))
}
