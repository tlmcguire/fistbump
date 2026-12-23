package discover

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"syscall"
	"time"
)

const (
	pageTimeout = 8 * time.Second
	maxPage     = 512 << 10 // a careers page is read as far as this and no further
	userAgent   = "fistbump/0.6 (local job application assistant; careers page check)"
)

// blockedIP reports addresses a careers-page fetch must never reach: this machine, the local network and
// anything not routable.
func blockedIP(ip net.IP) bool {
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() {
		return true
	}
	if v4 := ip.To4(); v4 != nil && v4[0] == 100 && v4[1]&0xc0 == 64 { // 100.64.0.0/10, carrier-grade NAT
		return true
	}
	return false
}

// checkRedirect follows at most five hops and never to a scheme other than http or https. The dialer checks
// the address of every hop.
func checkRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 || (req.URL.Scheme != "https" && req.URL.Scheme != "http") {
		return http.ErrUseLastResponse
	}
	return nil
}

// SafeClient checks the address at connect time, after DNS and for every redirect, so a name that resolves
// to a private address cannot get through. It uses no proxy, because a proxy would connect on our behalf and
// skip the check.
func SafeClient() *http.Client {
	dialer := &net.Dialer{
		Timeout: 4 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || blockedIP(ip) {
				return fmt.Errorf("refusing to connect to %s", host)
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: pageTimeout,
		Transport: &http.Transport{
			Proxy: nil, DialContext: dialer.DialContext, TLSHandshakeTimeout: 4 * time.Second, MaxIdleConnsPerHost: 1,
		},
		CheckRedirect: checkRedirect,
	}
}

// ParsePageURL checks a pasted careers page address: http or https, a host, no user info, no private or
// local host name or literal address. A link pasted without its scheme gets https.
func ParsePageURL(raw string) (*url.URL, error) { return parsePageURL(raw, false) }

// parsePageURL is ParsePageURL; allowLocal lets tests reach httptest servers on this machine.
func parsePageURL(raw string, allowLocal bool) (*url.URL, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return nil, ErrBadURL
	}
	if !strings.Contains(raw, "://") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") {
		return nil, ErrBadURL
	}
	host := strings.ToLower(strings.TrimSuffix(u.Hostname(), "."))
	if allowLocal {
		return u, nil
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".lan") || !strings.Contains(host, ".") && net.ParseIP(host) == nil {
		return nil, ErrBlockedURL
	}
	if ip := net.ParseIP(host); ip != nil && blockedIP(ip) {
		return nil, ErrBlockedURL
	}
	return u, nil
}

// fetchPage reads one page, at most maxPage bytes of it.
func fetchPage(ctx context.Context, hc *http.Client, u *url.URL) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, pageTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, ErrBadURL
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")
	res, err := hc.Do(req)
	if err != nil {
		if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%w: %v", ErrPage, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: HTTP %d", ErrPage, res.StatusCode)
	}
	if ct := strings.ToLower(res.Header.Get("Content-Type")); ct != "" && !strings.Contains(ct, "html") && !strings.Contains(ct, "text/plain") {
		return nil, fmt.Errorf("%w: not a web page", ErrPage)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxPage))
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrPage, err)
	}
	return body, nil
}
