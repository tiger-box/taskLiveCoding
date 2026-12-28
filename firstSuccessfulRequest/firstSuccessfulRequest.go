package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sync"
)

type FetchResult struct {
	URL  string
	Body []byte
}

func FirstSuccessfulRequest(ctx context.Context, client *http.Client, urls []string) (FetchResult, error) {
	if len(urls) == 0 {
		return FetchResult{}, fmt.Errorf("empty urls")
	}
	var wg sync.WaitGroup

	// создаем дочерный контекст, чтоб отменить отстальные запросы
	ctx, cancel := context.WithCancel(ctx)
	defer wg.Wait()
	defer cancel()

	if ctx.Err() != nil {
		return FetchResult{}, ctx.Err()
	}

	resCh, errCh := make(chan FetchResult, 1), make(chan error, len(urls))
	//defer close(errCh)
	//defer close(resCh)

	for _, url := range urls {
		wg.Add(1)
		go func() {
			defer wg.Done()

			req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
			if err != nil {
				errCh <- err
				return
			}
			resp, err := client.Do(req)
			if err != nil {
				errCh <- err
				return
			}
			defer resp.Body.Close()

			if resp.StatusCode >= http.StatusOK && resp.StatusCode <= 299 {
				body, err := io.ReadAll(resp.Body)
				if err != nil {
					errCh <- err
					return
				}

				select {
				case resCh <- FetchResult{URL: url, Body: body}:
					return
				case <-ctx.Done():
					return
				}
			}
			errCh <- fmt.Errorf("request to %s failed with status %d", url, resp.StatusCode)
		}()
	}

	var rErr error

	for range urls {
		select {
		case res := <-resCh:
			return res, nil
		case <-ctx.Done():
			return FetchResult{}, ctx.Err()
		case err := <-errCh:
			rErr = errors.Join(rErr, err)
		}

	}
	return FetchResult{}, rErr
}

func main() {

	ctx := context.Background()
	c := &http.Client{}

	urls := []string{"https://google.com", "https://devinity.com", "https://devinity"}

	res, err := FirstSuccessfulRequest(ctx, c, urls)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println(res.URL)
	fmt.Printf("Body: %.100s\n", res.Body)
	fmt.Println(len(res.Body))
}
