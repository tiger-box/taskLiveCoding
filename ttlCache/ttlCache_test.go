package main

// Приёмочные тесты. Запуск из папки ttlCache:  go test -race .
//
// Тесты работают с настоящим временем и проверяют только публичный API,
// поэтому подходят для любой реализации кэша.

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

const (
	longTTL  = time.Hour              // за время теста точно не истечёт
	shortTTL = 30 * time.Millisecond  // истечёт во время теста
	expiry   = 100 * time.Millisecond // после такой паузы shortTTL точно истёк
)

func mustSet(t *testing.T, c *TTLCache, key, value string, ttl time.Duration) {
	t.Helper()
	if err := c.Set(key, value, ttl); err != nil {
		t.Fatalf("Set(%q, %q, %v): неожиданная ошибка: %v", key, value, ttl, err)
	}
}

func wantValue(t *testing.T, c *TTLCache, key, want string) {
	t.Helper()
	if got, ok := c.Get(key); !ok || got != want {
		t.Errorf("Get(%q) = %q, %v; ожидалось %q, true", key, got, ok, want)
	}
}

func wantMissing(t *testing.T, c *TTLCache, key string) {
	t.Helper()
	if got, ok := c.Get(key); ok || got != "" {
		t.Errorf("Get(%q) = %q, %v; ожидалось \"\", false", key, got, ok)
	}
}

func TestGetMissingKey(t *testing.T) {
	c := NewTTLCache()
	wantMissing(t, c, "нет такого")
}

func TestSetAndGet(t *testing.T) {
	c := NewTTLCache()
	mustSet(t, c, "a", "1", longTTL)
	mustSet(t, c, "b", "2", longTTL)

	wantValue(t, c, "a", "1")
	wantValue(t, c, "b", "2")
	wantValue(t, c, "a", "1") // чтение не удаляет запись
}

// Пустая строка — обычное значение, а не признак отсутствия записи.
func TestEmptyValueIsStored(t *testing.T) {
	c := NewTTLCache()
	mustSet(t, c, "a", "", longTTL)
	wantValue(t, c, "a", "")
}

func TestSetReplacesValue(t *testing.T) {
	c := NewTTLCache()
	mustSet(t, c, "a", "old", longTTL)
	mustSet(t, c, "a", "new", longTTL)
	wantValue(t, c, "a", "new")
}

func TestDelete(t *testing.T) {
	c := NewTTLCache()
	mustSet(t, c, "a", "1", longTTL)
	mustSet(t, c, "b", "2", longTTL)

	c.Delete("a")
	wantMissing(t, c, "a")
	wantValue(t, c, "b", "2") // соседний ключ не задет

	c.Delete("a")          // повторное удаление допустимо
	c.Delete("нет такого") // и удаление отсутствующего ключа тоже

	mustSet(t, c, "a", "3", longTTL)
	wantValue(t, c, "a", "3")
}

func TestInvalidTTL(t *testing.T) {
	for _, ttl := range []time.Duration{0, -1, -time.Hour} {
		t.Run(ttl.String(), func(t *testing.T) {
			c := NewTTLCache()
			if err := c.Set("new", "x", ttl); err == nil {
				t.Errorf("Set с ttl=%v: ожидалась ошибка, получен nil", ttl)
			}
			wantMissing(t, c, "new")

			// Неудачный Set не должен портить уже существующую запись.
			mustSet(t, c, "a", "old", longTTL)
			if err := c.Set("a", "x", ttl); err == nil {
				t.Errorf("Set с ttl=%v: ожидалась ошибка, получен nil", ttl)
			}
			wantValue(t, c, "a", "old")
		})
	}
}

// У каждой записи свой TTL: короткая истекает, длинная остаётся.
func TestExpiration(t *testing.T) {
	c := NewTTLCache()
	mustSet(t, c, "short", "1", shortTTL)
	mustSet(t, c, "long", "2", longTTL)

	time.Sleep(expiry)
	wantMissing(t, c, "short")
	wantValue(t, c, "long", "2")

	// После истечения ключ можно использовать снова.
	mustSet(t, c, "short", "3", longTTL)
	wantValue(t, c, "short", "3")
}

// Замена начинает новый TTL, старый больше не действует.
func TestSetRestartsTTL(t *testing.T) {
	c := NewTTLCache()
	mustSet(t, c, "longer", "old", shortTTL)
	mustSet(t, c, "longer", "new", longTTL)
	mustSet(t, c, "shorter", "old", longTTL)
	mustSet(t, c, "shorter", "new", shortTTL)

	time.Sleep(expiry)
	wantValue(t, c, "longer", "new")
	wantMissing(t, c, "shorter")
}

// TTL удалённой записи не должен влиять на новую запись с тем же ключом.
func TestSetAfterDeleteHasOwnTTL(t *testing.T) {
	c := NewTTLCache()
	mustSet(t, c, "a", "old", shortTTL)
	c.Delete("a")
	mustSet(t, c, "a", "new", longTTL)

	time.Sleep(expiry)
	wantValue(t, c, "a", "new")
}

// Чтение не продлевает жизнь записи.
func TestGetDoesNotExtendTTL(t *testing.T) {
	c := NewTTLCache()
	mustSet(t, c, "a", "1", shortTTL)

	for start := time.Now(); time.Since(start) < expiry; {
		c.Get("a")
		time.Sleep(time.Millisecond)
	}
	wantMissing(t, c, "a")
}

// Каждая горутина работает со своим ключом, поэтому результат известен точно.
func TestConcurrentDifferentKeys(t *testing.T) {
	c := NewTTLCache()
	var wg sync.WaitGroup

	for g := range 50 {
		wg.Go(func() {
			key := fmt.Sprintf("key-%d", g)
			for i := range 200 {
				value := fmt.Sprintf("%d-%d", g, i)
				if err := c.Set(key, value, longTTL); err != nil {
					t.Errorf("Set(%q): неожиданная ошибка: %v", key, err)
					return
				}
				wantValue(t, c, key, value)
			}
			if g%2 == 0 {
				c.Delete(key)
			}
		})
	}
	wg.Wait()

	for g := range 50 {
		key := fmt.Sprintf("key-%d", g)
		if g%2 == 0 {
			wantMissing(t, c, key)
		} else {
			wantValue(t, c, key, fmt.Sprintf("%d-199", g))
		}
	}
}

// Все горутины пишут, читают и удаляют одни и те же ключи, часть записей
// истекает на ходу. Get может не найти ключ, но чужое значение вернуть не может.
func TestConcurrentSameKeys(t *testing.T) {
	c := NewTTLCache()
	keys := []string{"a", "b", "c"}
	var wg sync.WaitGroup

	for g := range 50 {
		wg.Go(func() {
			for i := range 500 {
				key := keys[(g+i)%len(keys)]
				switch g % 5 {
				case 0:
					c.Delete(key)
				case 1, 2:
					ttl := longTTL
					if i%2 == 0 {
						ttl = time.Microsecond
					}
					if err := c.Set(key, "value-"+key, ttl); err != nil {
						t.Errorf("Set(%q): неожиданная ошибка: %v", key, err)
						return
					}
				default:
					got, ok := c.Get(key)
					if ok && got != "value-"+key || !ok && got != "" {
						t.Errorf("Get(%q) = %q, %v: некорректный результат", key, got, ok)
						return
					}
				}
			}
		})
	}
	wg.Wait()

	// После нагрузки кэш остаётся рабочим.
	for _, key := range keys {
		mustSet(t, c, key, "final", longTTL)
		wantValue(t, c, key, "final")
	}
}
