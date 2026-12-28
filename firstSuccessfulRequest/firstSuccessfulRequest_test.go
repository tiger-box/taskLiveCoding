// Из папки задачи: go test firstSuccessfulRequest.go firstSuccessfulRequest_test.go
// synctest управляет виртуальным временем и выявляет зависшие горутины.
package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type body struct {
	io.Reader
	closed atomic.Bool
}

func (b *body) Close() error { b.closed.Store(true); return nil }

func TestFirst(t *testing.T) {
	const a, b, c = "https://a.test", "https://b.test", "https://c.test"
	for _, tc := range []struct {
		name          string
		codes         []int
		want          string
		empty, cancel bool
	}{
		{"parallel", []int{200, 299, 200}, b, false, false},
		{"badStatus", []int{200, 300, 199}, a, false, false},
		{"network", []int{204, 0, 503}, a, true, false},
		{"allFailed", []int{404, 0, 500}, "", false, false},
		{"emptyList", nil, "", false, false},
		{"cancel", []int{200, 200, 200}, "", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				urls := []string{a, b, c}[:len(tc.codes)]
				var calls [3]atomic.Int32
				var bodies [3]body
				var stopped atomic.Int32
				client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
					i, ok := map[string]int{a: 0, b: 1, c: 2}[r.URL.String()]
					if !ok || i >= len(urls) || r.Method != "GET" || calls[i].Add(1) != 1 {
						t.Errorf("неожиданный запрос %s %s", r.Method, r.URL)
						return nil, errors.New("запрос")
					}
					select {
					case <-r.Context().Done():
						stopped.Add(1)
						return nil, r.Context().Err()
					case <-time.After([]time.Duration{3 * time.Second, time.Second, 2 * time.Second}[i]):
					}
					if tc.codes[i] == 0 {
						return nil, errors.New("сеть")
					}
					s := "ответ " + r.URL.String()
					if tc.empty {
						s = ""
					}
					bodies[i].Reader = strings.NewReader(s)
					return &http.Response{StatusCode: tc.codes[i], Body: &bodies[i]}, nil
				})}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				if tc.cancel {
					time.AfterFunc(time.Millisecond, cancel)
				}
				start := time.Now()
				type result struct {
					v   FetchResult
					err error
				}
				done := make(chan result, 1)
				go func() { v, err := FirstSuccessfulRequest(ctx, client, urls); done <- result{v, err} }()
				select {
				case res := <-done:
					if tc.want == "" {
						if res.err == nil {
							t.Error("ожидали ошибку")
						}
					} else {
						wantBody := "ответ " + tc.want
						if tc.empty {
							wantBody = ""
						}
						if res.err != nil || res.v.URL != tc.want || string(res.v.Body) != wantBody {
							t.Errorf("ожидали %q и тело %q, получили %q, %q, ошибка %v", tc.want, wantBody, res.v.URL, res.v.Body, res.err)
						}
					}
				case <-time.After(8 * time.Second):
					t.Fatal("функция зависла")
				}
				limit := 3 * time.Second
				if tc.want == b {
					limit = time.Second
				}
				if tc.cancel {
					limit = time.Millisecond
				}
				if elapsed := time.Since(start); elapsed > limit {
					t.Errorf("ожидали результат за %v, прошло %v", limit, elapsed)
				}
				synctest.Wait()
				for i, u := range urls {
					if calls[i].Load() != 1 {
						t.Errorf("ожидали один GET к %s, получили %d", u, calls[i].Load())
					}
					if bodies[i].Reader != nil && !bodies[i].closed.Load() {
						t.Errorf("тело ответа %s не закрыто", u)
					}
				}
				if tc.cancel && stopped.Load() != 3 || tc.want == b && stopped.Load() != 2 {
					t.Error("остались незавершённые запросы")
				}
			})
		})
	}
}
