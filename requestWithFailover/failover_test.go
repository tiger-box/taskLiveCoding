// go test ./... . synctest контролирует время и завершение горутин без сети.
package failover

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
func TestRequests(t *testing.T) {
	urls := []string{"https://a.test", "https://b.test", "https://c.test", "https://d.test"}
	for _, tc := range []struct {
		name  string
		codes []int
		want  int
	}{
		{"first", []int{200, 500}, 1}, {"fallback", []int{0, 503, 299, 200}, 3}, {"failed", []int{404, 300, 0}, 0}, {"empty", nil, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			bodies := make([]*body, len(tc.codes))
			for i := range bodies {
				bodies[i] = &body{Reader: strings.NewReader("ответ " + urls[i])}
			}
			client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				i := int(calls.Add(1)) - 1
				if i >= len(tc.codes) || r.Method != "GET" || r.URL.String() != urls[i] {
					t.Errorf("неожиданный запрос %s %s", r.Method, r.URL)
					return nil, errors.New("порядок")
				}
				if tc.codes[i] == 0 {
					return nil, errors.New("сеть")
				}
				return &http.Response{StatusCode: tc.codes[i], Body: bodies[i]}, nil
			})}
			got, err := RequestWithFailover(context.Background(), client, append([]string{}, urls[:len(tc.codes)]...))
			n := tc.want
			if n == 0 {
				n = len(tc.codes)
				if err == nil {
					t.Fatal("ожидали ошибку")
				}
				for _, u := range urls[:n] {
					if !strings.Contains(err.Error(), u) {
						t.Errorf("нет сведений о %s в %v", u, err)
					}
				}
			} else if err != nil || got.URL != urls[n-1] || string(got.Body) != "ответ "+urls[n-1] {
				t.Errorf("неверный результат %+v, ошибка %v", got, err)
			}
			if int(calls.Load()) != n {
				t.Errorf("ожидали %d запросов, получили %d", n, calls.Load())
			}
			for i, b := range bodies[:n] {
				if tc.codes[i] != 0 && !b.closed.Load() {
					t.Errorf("не закрыто тело ответа %d", i+1)
				}
			}
		})
	}
}
func TestCancel(t *testing.T) {
	for _, before := range []bool{true, false} {
		synctest.Test(t, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var calls atomic.Int32
			client := &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				calls.Add(1)
				cancel()
				select {
				case <-r.Context().Done():
				case <-time.After(time.Second):
					t.Error("запрос не отменился")
				}
				return nil, context.Canceled
			})}
			want := int32(1)
			if before {
				cancel()
				want = 0
			}
			_, err := RequestWithFailover(ctx, client, []string{"https://a.test", "https://b.test"})
			if err == nil || calls.Load() != want {
				t.Errorf("при отмене ожидали ошибку и %d запросов, получили %v и %d", want, err, calls.Load())
			}
		})
	}
}
