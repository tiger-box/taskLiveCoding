package main

import (
	"maps"
	"testing"
	"testing/synctest"
)

// source returns a channel that yields values and is closed by the producer.
func source(values ...int) <-chan int {
	ch := make(chan int)
	go func() {
		defer close(ch)
		for _, v := range values {
			ch <- v
		}
	}()
	return ch
}

func closedChan() <-chan int {
	ch := make(chan int)
	close(ch)
	return ch
}

// collect reads out until it is closed and counts each value.
func collect(out <-chan int) map[int]int {
	got := map[int]int{}
	for v := range out {
		got[v]++
	}
	return got
}

// synctest.Test fails if any goroutine started inside the bubble
// is still blocked when the test function returns — i.e. a goroutine leak.
func TestMerge(t *testing.T) {
	tests := []struct {
		name   string
		inputs func() []<-chan int
		want   map[int]int
	}{
		{
			name:   "no channels",
			inputs: func() []<-chan int { return nil },
			want:   map[int]int{},
		},
		{
			name:   "single channel",
			inputs: func() []<-chan int { return []<-chan int{source(1, 2, 3)} },
			want:   map[int]int{1: 1, 2: 1, 3: 1},
		},
		{
			name:   "single closed channel",
			inputs: func() []<-chan int { return []<-chan int{closedChan()} },
			want:   map[int]int{},
		},
		{
			name: "several channels with duplicates across them",
			inputs: func() []<-chan int {
				return []<-chan int{source(1, 2, 3), source(3, 4), source(5)}
			},
			want: map[int]int{1: 1, 2: 1, 3: 2, 4: 1, 5: 1},
		},
		{
			name: "several channels including an already closed one",
			inputs: func() []<-chan int {
				return []<-chan int{source(1, 2), closedChan(), source(3)}
			},
			want: map[int]int{1: 1, 2: 1, 3: 1},
		},
		{
			name:   "only nil channel",
			inputs: func() []<-chan int { return []<-chan int{nil} },
			want:   map[int]int{},
		},
		{
			name: "nil channel among others",
			inputs: func() []<-chan int {
				return []<-chan int{source(1, 2), nil, source(3)}
			},
			want: map[int]int{1: 1, 2: 1, 3: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				got := collect(Merge(tt.inputs()...))
				if !maps.Equal(got, tt.want) {
					t.Errorf("got %v, want %v", got, tt.want)
				}
			})
		})
	}
}

// Merge must not close the input channels: closing them here would panic
// with "close of closed channel" if Merge had already done it.
func TestMergeDoesNotCloseInputs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b := make(chan int), make(chan int)
		out := Merge(a, b)

		go func() {
			a <- 1
			b <- 2
			close(a)
			close(b)
		}()

		if got, want := collect(out), (map[int]int{1: 1, 2: 1}); !maps.Equal(got, want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})
}

func TestMergeManyValues(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const channels, perChannel = 10, 1000
		inputs := make([]<-chan int, channels)
		want := map[int]int{}
		for i := range channels {
			vals := make([]int, perChannel)
			for j := range perChannel {
				vals[j] = i*perChannel + j
				want[vals[j]] = 1
			}
			inputs[i] = source(vals...)
		}

		if got := collect(Merge(inputs...)); !maps.Equal(got, want) {
			t.Errorf("got %d distinct values, want %d", len(got), len(want))
		}
	})
}
