package main

import (
	"context"
	"fmt"
	"sync"
)

type Task func(context.Context) (any, error)

type TaskResult struct {
	Value any
	Err   error
}

// RunTasks выполняет независимые задачи. ТЗ: docs/Live_coding.md, раздел 8.
func RunTasks(ctx context.Context, concurrency int, tasks []Task) ([]TaskResult, error) {
	if concurrency <= 0 {
		return []TaskResult{}, fmt.Errorf("concurrency must be grater 0")
	}

	if ctx.Err() != nil {
		return []TaskResult{}, ctx.Err()
	}

	if len(tasks) == 0 {
		return []TaskResult{}, nil
	}

	result := make([]TaskResult, len(tasks))
	var wg sync.WaitGroup
	sem := make(chan struct{}, concurrency)

	for i := range len(tasks) {
		if ctx.Err() != nil {
			break
		}

		sem <- struct{}{}
		wg.Add(1)

		go func() {
			defer wg.Done()
			defer func() {
				<-sem
			}()

			if tasks[i] == nil {
				result[i] = TaskResult{Err: fmt.Errorf("task is nil")}
				return
			}

			if ctx.Err() != nil {
				result[i] = TaskResult{Err: ctx.Err()}
				return
			}

			value, err := tasks[i](ctx)
			result[i] = TaskResult{Value: value, Err: err}
		}()
	}
	wg.Wait()
	return result, ctx.Err()
}
