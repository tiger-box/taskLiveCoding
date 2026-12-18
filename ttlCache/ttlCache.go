package main

import (
	"fmt"
	"sync"
	"time"
)

type TTLCache struct {
	data map[string]entry
	mu   sync.Mutex
}

type entry struct {
	value     string
	expiresAt time.Time
}

// NewTTLCache создаёт пустой кэш.
func NewTTLCache() *TTLCache {
	return &TTLCache{data: make(map[string]entry)}
}

// Set добавляет или заменяет значение и начинает для него новый TTL.
// TTL должен быть положительным, иначе — ошибка, запись не сохраняется.
func (c *TTLCache) Set(key, value string, ttl time.Duration) error {
	if ttl <= 0 {
		return fmt.Errorf("ttl less negative meaning %d", ttl)
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.data[key] = entry{
		value:     value,
		expiresAt: time.Now().Add(ttl),
	}

	return nil
}

func (c *TTLCache) Get(key string) (value string, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if e, ok := c.data[key]; ok {
		if time.Now().Before(e.expiresAt) {
			return e.value, true
		}

		delete(c.data, key)
		return "", false
	}

	return "", false
}

func (c *TTLCache) Delete(key string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.data, key)
}

func main() {

	cashe := NewTTLCache()

	fmt.Println(cashe.Set("1", "молко", 3*time.Hour))

}
