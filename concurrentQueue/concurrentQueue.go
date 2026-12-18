package main

import (
	"fmt"
	"sync"
)

type ConcurrentQueue struct {
	mu   sync.Mutex
	data []int
}

// NewConcurrentQueue создаёт пустую очередь.
func NewConcurrentQueue() *ConcurrentQueue {
	return &ConcurrentQueue{data: make([]int, 0)}

}

// Enqueue добавляет значение в конец очереди.
func (q *ConcurrentQueue) Enqueue(value int) {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.data = append(q.data, value)
}

// Dequeue возвращает и удаляет самое раннее значение.
// Если очередь пуста — ok == false.
func (q *ConcurrentQueue) Dequeue() (value int, ok bool) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if len(q.data) == 0 {
		return 0, false
	}

	value = q.data[0]
	q.data = q.data[1:]

	return value, true
}

// Len возвращает число значений в очереди на момент вызова.
func (q *ConcurrentQueue) Len() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.data)
}

func main() {
	q := NewConcurrentQueue()

	var wg sync.WaitGroup

	for i := 0; i < 1000; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q.Enqueue(1)

		}()
	}

	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			q.Dequeue()
		}()
	}
	wg.Wait()

	for _, v := range q.data {
		fmt.Println(v, len(q.data))
	}

}
