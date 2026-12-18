package main

// Приёмочные тесты. Запуск:  go test -race .  (из папки concurrentQueue)
//
// Все тесты обёрнуты в synctest.Test. Он ждёт завершения ВСЕХ горутин,
// запущенных внутри теста. Если какой-то вызов зависнет навсегда
// (например, Dequeue ждёт значение вместо ok == false), тест упадёт
// с понятным сообщением, а потом synctest сообщит про deadlock.
// Время внутри synctest виртуальное, поэтому таймауты не тормозят прогон.
//
// Флаг -race обязателен: без него гонка (data race — два обращения к одной
// памяти из разных горутин без синхронизации) может пройти незамеченной.

import (
	"fmt"
	"runtime"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// within выполняет fn в отдельной горутине и ждёт минуту виртуального времени.
// Если fn не вернулась — тест падает с сообщением what.
func within(t *testing.T, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		fn()
	}()
	select {
	case <-done:
	case <-time.After(time.Minute):
		t.Fatalf("%s: вызов не вернулся за минуту — он заблокировался навсегда", what)
	}
}

func newQueue(t *testing.T) *ConcurrentQueue {
	t.Helper()
	q := NewConcurrentQueue()
	if q == nil {
		t.Fatal("NewConcurrentQueue вернул nil")
	}
	return q
}

func mustLen(t *testing.T, q *ConcurrentQueue, want int, when string) {
	t.Helper()
	var got int
	within(t, "Len", func() { got = q.Len() })
	if got != want {
		t.Fatalf("%s: Len() = %d, ожидали %d", when, got, want)
	}
}

func mustDequeue(t *testing.T, q *ConcurrentQueue, want int, when string) {
	t.Helper()
	var v int
	var ok bool
	within(t, "Dequeue", func() { v, ok = q.Dequeue() })
	if !ok {
		t.Fatalf("%s: Dequeue() вернул ok == false, а ожидали значение %d", when, want)
	}
	if v != want {
		t.Fatalf("%s: Dequeue() = %d, ожидали %d (нарушен порядок FIFO — «первым пришёл, первым ушёл»)", when, v, want)
	}
}

func mustEmpty(t *testing.T, q *ConcurrentQueue, when string) {
	t.Helper()
	var v int
	var ok bool
	within(t, "Dequeue на пустой очереди", func() { v, ok = q.Dequeue() })
	if ok {
		t.Fatalf("%s: очередь должна быть пустой, но Dequeue() вернул (%d, true)", when, v)
	}
}

// Критерий: последовательные операции подтверждают FIFO и корректную длину.
func TestSequentialFIFOAndLen(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue(t)
		mustLen(t, q, 0, "новая очередь")
		for i := 1; i <= 5; i++ {
			within(t, "Enqueue", func() { q.Enqueue(i * 10) })
			mustLen(t, q, i, fmt.Sprintf("после %d Enqueue", i))
		}
		for i := 1; i <= 5; i++ {
			mustDequeue(t, q, i*10, fmt.Sprintf("Dequeue №%d", i))
			mustLen(t, q, 5-i, fmt.Sprintf("после %d Dequeue", i))
		}
		mustEmpty(t, q, "после того как забрали все 5 значений")
	})
}

// Требование: пустая очередь возвращает ok == false и не блокируется.
func TestEmptyQueue(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue(t)
		mustEmpty(t, q, "новая очередь")
		mustEmpty(t, q, "повторный Dequeue пустой очереди")
		mustLen(t, q, 0, "Dequeue пустой очереди не должен менять длину")

		within(t, "Enqueue", func() { q.Enqueue(7) })
		mustDequeue(t, q, 7, "после Enqueue(7)")
		mustEmpty(t, q, "очередь опустела снова")
		mustLen(t, q, 0, "очередь опустела снова")
	})
}

// Значение 0 — обычное значение. Пустоту сообщает только ok.
func TestZeroValueIsStored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue(t)
		within(t, "Enqueue", func() { q.Enqueue(0) })
		within(t, "Enqueue", func() { q.Enqueue(-1) })
		mustLen(t, q, 2, "после Enqueue(0), Enqueue(-1)")
		mustDequeue(t, q, 0, "первым положили 0")
		mustDequeue(t, q, -1, "вторым положили -1")
		mustEmpty(t, q, "после двух Dequeue")
	})
}

// Вперемешку: добавление и получение чередуются — порядок FIFO сохраняется.
func TestInterleavedFIFO(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue(t)
		next := 0 // какое значение ожидаем следующим
		put := 0  // какое значение положим следующим
		for round := 1; round <= 50; round++ {
			for range 3 {
				within(t, "Enqueue", func() { q.Enqueue(put) })
				put++
			}
			for range 2 {
				mustDequeue(t, q, next, fmt.Sprintf("раунд %d", round))
				next++
			}
		}
		mustLen(t, q, put-next, "после 50 раундов (3 Enqueue + 2 Dequeue)")
		for next < put {
			mustDequeue(t, q, next, "дочитываем остаток")
			next++
		}
		mustEmpty(t, q, "после дочитывания")
	})
}

// Ограничение: нет глобального состояния — две очереди независимы.
func TestQueuesAreIndependent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newQueue(t)
		b := newQueue(t)
		within(t, "Enqueue", func() { a.Enqueue(1) })
		within(t, "Enqueue", func() { a.Enqueue(2) })
		within(t, "Enqueue", func() { b.Enqueue(100) })

		mustLen(t, a, 2, "очередь A (в неё положили 2 значения; значение из B попало в A?)")
		mustLen(t, b, 1, "очередь B (в неё положили 1 значение)")
		mustDequeue(t, b, 100, "очередь B")
		mustEmpty(t, b, "очередь B")
		mustDequeue(t, a, 1, "очередь A")
		mustDequeue(t, a, 2, "очередь A")
		mustEmpty(t, a, "очередь A")
	})
}

// Ограничение: очередь не ограничивает число элементов —
// Enqueue не должен блокироваться, сколько бы значений ни лежало.
func TestUnbounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue(t)
		const n = 100_000
		within(t, fmt.Sprintf("%d Enqueue подряд без Dequeue (очередь ограничена по размеру?)", n), func() {
			for i := range n {
				q.Enqueue(i)
			}
		})
		mustLen(t, q, n, "после 100 000 Enqueue")
		within(t, "опустошение очереди", func() {
			for i := range n {
				v, ok := q.Dequeue()
				if !ok || v != i {
					t.Errorf("Dequeue №%d = (%d, %v), ожидали (%d, true)", i+1, v, ok, i)
					return
				}
			}
		})
		mustEmpty(t, q, "после опустошения")
	})
}

// Критерий: конкурентное добавление уникальных значений, потом опустошение —
// нет потерь и повторов. Значения одного производителя идут в его порядке
// (его операции завершались одна за другой, значит FIFO их упорядочивает).
func TestConcurrentEnqueueThenDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue(t)
		const producers, perProducer = 50, 200
		const total = producers * perProducer

		var wg sync.WaitGroup
		for p := range producers {
			wg.Go(func() {
				for i := range perProducer {
					q.Enqueue(p*perProducer + i)
					runtime.Gosched() // даём другим горутинам вклиниться
				}
			})
		}
		within(t, "ожидание производителей", wg.Wait)

		mustLen(t, q, total, fmt.Sprintf("после %d конкурентных Enqueue", total))

		seen := make(map[int]int, total)
		lastOf := make(map[int]int, producers) // производитель → последнее его значение
		for k := range total {
			var v int
			var ok bool
			within(t, "Dequeue", func() { v, ok = q.Dequeue() })
			if !ok {
				t.Fatalf("Dequeue №%d вернул ok == false, а в очереди должно было остаться %d значений — значения потеряны", k+1, total-k)
			}
			if v < 0 || v >= total {
				t.Fatalf("Dequeue вернул %d — такого значения никто не добавлял", v)
			}
			seen[v]++
			if seen[v] > 1 {
				t.Fatalf("значение %d получено дважды — дублирование", v)
			}
			p := v / perProducer
			if last, ok := lastOf[p]; ok && v < last {
				t.Fatalf("производитель %d добавил %d раньше %d, а получили наоборот — нарушен FIFO", p, v, last)
			}
			lastOf[p] = v
		}
		mustEmpty(t, q, "после получения всех значений")
		mustLen(t, q, 0, "после получения всех значений")
	})
}

// Требование: одновременные вызовы всех методов (производители, потребители
// и Len) — без гонок, потерь и повторов. Ловится в основном флагом -race.
func TestConcurrentProducersAndConsumers(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		q := newQueue(t)
		const producers, consumers, perProducer = 8, 8, 500
		const total = producers * perProducer

		var prodWG sync.WaitGroup
		for p := range producers {
			prodWG.Go(func() {
				for i := range perProducer {
					q.Enqueue(p*perProducer + i)
					if i%16 == 0 {
						runtime.Gosched()
					}
				}
			})
		}

		var mu sync.Mutex
		seen := make(map[int]int, total)
		got := 0
		stop := make(chan struct{}) // закрывается, если тест сдаётся по таймауту
		var consWG sync.WaitGroup
		for range consumers {
			consWG.Go(func() {
				for {
					select {
					case <-stop:
						return
					default:
					}
					mu.Lock()
					if got >= total {
						mu.Unlock()
						return
					}
					mu.Unlock()

					_ = q.Len() // Len вызывается одновременно с Enqueue/Dequeue
					v, ok := q.Dequeue()
					if !ok {
						time.Sleep(10 * time.Millisecond) // очередь пока пуста — подождём
						continue
					}
					mu.Lock()
					seen[v]++
					got++
					mu.Unlock()
				}
			})
		}

		within(t, "ожидание производителей", prodWG.Wait)
		done := make(chan struct{})
		go func() { consWG.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(time.Minute):
			close(stop)
			<-done
			mu.Lock()
			n := got
			mu.Unlock()
			t.Fatalf("потребители за минуту получили только %d из %d значений — значения потеряны", n, total)
		}

		for v := range total {
			switch seen[v] {
			case 1:
			case 0:
				t.Errorf("значение %d потеряно", v)
			default:
				t.Errorf("значение %d получено %d раз — дублирование", v, seen[v])
			}
		}
		mustEmpty(t, q, "после получения всех значений")
		mustLen(t, q, 0, "после получения всех значений")
	})
}
