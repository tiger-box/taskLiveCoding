package main

import (
	"fmt"
	"sync"
)

func Merge(channels ...<-chan int) <-chan int {

	out := make(chan int)
	var wg sync.WaitGroup

	wg.Add(len(channels))

	for _, channel := range channels {

		if channel == nil {
			wg.Done()
			continue
		}

		go func() {
			defer wg.Done()

			for v := range channel {
				out <- v
			}
		}()
	}

	go func() {
		wg.Wait()
		close(out)
	}()

	return out
}
func main() {

	a := make(chan int)
	b := make(chan int)
	c := make(chan int)

	array := []int{1, 3, 5, 7, 12, 15, 21}

	go func() {
		for _, v := range array {
			a <- v
		}
		close(a)
	}()

	go func() {
		for _, v := range array {
			b <- v
		}
		close(b)
	}()

	go func() {
		for _, v := range array {
			c <- v
		}
		close(c)
	}()

	result := Merge(a, b, c)

	for v := range result {
		fmt.Println(v)
	}

}
