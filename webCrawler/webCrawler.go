package main

import (
	"context"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
)

type Crawler struct {
	Client *http.Client
}

func (c *Crawler) Crawl(ctx context.Context, startURL string, maxDepth int) ([]string, error) {
	if maxDepth < 0 {
		return []string{}, fmt.Errorf("invalid maxDepth")
	}

	root, err := url.Parse(startURL)
	if err != nil {
		return []string{}, err
	}

	if ctx.Err() != nil {
		return []string{}, ctx.Err()
	}

	root.Fragment = ""

	clnt := c.Client
	if clnt == nil {
		clnt = http.DefaultClient
	}
	client := *clnt
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error { return http.ErrUseLastResponse }

	re := regexp.MustCompile(`(?i)<a\s+(?:(?:[^>"']|"[^"]*"|'[^']*')*?\s)??href\s*=\s*(?:"([^"]*)"|'([^']*)'|([^\s"'=<>\x60]+))`)

	var result []string
	visited := map[string]struct{}{root.String(): {}}

	queue := []string{root.String()}

	for depth := 0; depth <= maxDepth && len(queue) > 0; depth++ {
		var next []string

		for _, addr := range queue {
			if ctx.Err() != nil {
				return result, ctx.Err()
			}

			req, err := http.NewRequestWithContext(ctx, http.MethodGet, addr, nil)
			if err != nil {
				continue
			}

			resp, err := client.Do(req)
			if err != nil {
				if ctx.Err() != nil {
					return result, ctx.Err()
				}
				continue
			}

			if resp.StatusCode < 200 || resp.StatusCode >= 300 {
				resp.Body.Close()
				continue
			}

			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				continue
			}

			result = append(result, addr)

			if depth == maxDepth {
				continue
			}

			matches := re.FindAllStringSubmatch(string(body), -1)

			for _, match := range matches {
				href := html.UnescapeString(match[1] + match[2] + match[3])
				u, err := req.URL.Parse(href)
				if err != nil || root.Hostname() != u.Hostname() {
					continue
				}

				u.Fragment = ""

				if _, ok := visited[u.String()]; ok {
					continue
				}

				visited[u.String()] = struct{}{}
				next = append(next, u.String())
			}
		}

		queue = next
	}

	return result, ctx.Err()
}
