package failover

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
)

type FailoverResult struct {
	URL  string
	Body []byte
}

// RequestWithFailover выполняет GET по порядку до первого успеха.
// ТЗ: docs/Live_coding.md, раздел 5.
func RequestWithFailover(ctx context.Context, client *http.Client, urls []string) (FailoverResult, error) {
	if len(urls) == 0 {
		return FailoverResult{}, fmt.Errorf("empty urls")
	}
	var rErr error

	for _, url := range urls {
		if ctx.Err() != nil {
			return FailoverResult{URL: ""}, ctx.Err()
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			rErr = errors.Join(rErr, err)
			continue
		}

		resp, err := client.Do(req)
		if err != nil {
			rErr = errors.Join(rErr, err)
			continue
		}

		if resp.StatusCode >= http.StatusOK && resp.StatusCode <= 299 {
			body, err := io.ReadAll(resp.Body)
			resp.Body.Close()
			if err != nil {
				rErr = errors.Join(rErr, fmt.Errorf("%s: %w", url, err))
				continue
			}
			return FailoverResult{URL: url, Body: body}, nil
		}
		resp.Body.Close()
		rErr = errors.Join(rErr, fmt.Errorf("request to %s failed with status %d", url, resp.StatusCode))
	}

	return FailoverResult{}, rErr
}
