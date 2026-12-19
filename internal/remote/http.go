package remote

import (
	"context"
	"fmt"
	"io"
	"net/http"
)

// fetchURL downloads an https document. The token, when non-empty, is sent as
// a bearer header on the initial request only; a redirect to a different
// origin is refused when a token is set, and a redirect off https is always
// refused.
func (f *Fetcher) fetchURL(ctx context.Context, src Source, token string) ([]byte, error) {
	client := &http.Client{
		Timeout:   f.timeout,
		Transport: f.transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) > f.maxRedirects {
				return fmt.Errorf("stopped after %d redirects", f.maxRedirects)
			}
			if req.URL.Scheme != "https" {
				return fmt.Errorf("refusing redirect to insecure URL %s: use https", req.URL)
			}
			if token != "" && len(via) > 0 {
				first := via[0].URL
				if req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
					return fmt.Errorf("refusing authenticated redirect to different origin")
				}
			}
			return nil
		},
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch %s: %w", src.Canonical(), err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to fetch %s: HTTP %d", src.Canonical(), resp.StatusCode)
	}
	if resp.ContentLength > f.maxBytes {
		return nil, fmt.Errorf("content exceeds maximum size of %d bytes", f.maxBytes)
	}
	content, err := readLimited(resp.Body, f.maxBytes)
	if err != nil {
		return nil, fmt.Errorf("failed to read response: %w", err)
	}
	return content, nil
}

func readLimited(reader io.Reader, maxBytes int64) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(content)) > maxBytes {
		return nil, fmt.Errorf("content exceeds maximum size of %d bytes", maxBytes)
	}
	return content, nil
}
