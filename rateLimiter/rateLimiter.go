package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type RateLimiter struct {
	mu  sync.Mutex
	n   int
	d   time.Duration
	req []time.Time
}

func NewRateLimiter(n int, d time.Duration) (*RateLimiter, error) {

	if n <= 0 || d <= 0 {
		return nil, errors.New("invalid rate limiter parameters")
	}

	return &RateLimiter{n: n, d: d}, nil
}
func (r *RateLimiter) Wait(ctx context.Context) error {

	// err := ctx.Err()
	// if err != nil {
	// 	return err
	// }

	for {
		r.mu.Lock()

		err := ctx.Err()
		if err != nil {
			r.mu.Unlock()
			return err
		}

		for len(r.req) > 0 && time.Until(r.req[0].Add(r.d)) <= 0 {
			r.req = r.req[1:]

		}

		if len(r.req) < r.n {
			r.req = append(r.req, time.Now())
			r.mu.Unlock()
			return nil
		}
		wtime := time.Until(r.req[0].Add(r.d))
		r.mu.Unlock()

		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wtime):
			continue
		}
	}
}

func main() {

	var wg sync.WaitGroup
	ctx := context.Background()
	start := time.Now()

	limit, err := NewRateLimiter(5, 10*time.Second)
	if err != nil {
		fmt.Println(err)
		return
	}

	for i := 0; i < 10; i++ {
		wg.Add(1)

		go func() {
			defer wg.Done()
			err := limit.Wait(ctx)
			if err != nil {
				fmt.Println(err)
				return
			}
			fmt.Printf("Горутина №%d прошла через %v\n",
				i, time.Since(start).Round(time.Millisecond))
		}()
	}

	wg.Wait()
}
