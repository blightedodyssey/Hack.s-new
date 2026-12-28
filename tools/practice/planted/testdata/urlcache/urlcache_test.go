package main

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestSetGetAndCopyIsolation(t *testing.T) {
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	c := NewWithClock(time.Minute, func() time.Time { return now })

	orig := []byte("hello")
	c.Set("https://example.test/a", orig)
	orig[0] = 'X'

	got, ok := c.Get("https://example.test/a")
	if !ok || string(got) != "hello" {
		t.Fatalf("Get = (%q, %v), want (\"hello\", true)", got, ok)
	}
	got[0] = 'Y'
	again, ok := c.Get("https://example.test/a")
	if !ok || string(again) != "hello" {
		t.Fatalf("second Get = (%q, %v), want (\"hello\", true)", again, ok)
	}
}

func TestExpiryAndPurge(t *testing.T) {
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	c := NewWithClock(30*time.Second, func() time.Time { return now })

	c.Set("a", []byte("1"))
	c.Set("b", []byte("2"))
	now = now.Add(30 * time.Second)

	if _, ok := c.Get("a"); ok {
		t.Fatal("expected key a to be expired")
	}
	if n := c.PurgeExpired(); n != 1 {
		t.Fatalf("PurgeExpired = %d, want 1", n)
	}
	if c.Len() != 0 {
		t.Fatalf("Len = %d, want 0", c.Len())
	}
	st := c.Stats()
	if st.Misses != 1 || st.Evictions != 2 {
		t.Fatalf("Stats = %+v, want misses=1 evictions=2", st)
	}
}

func TestConcurrentSetGet(t *testing.T) {
	c := New(time.Minute)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			key := fmt.Sprintf("k-%d", id)
			val := fmt.Appendf(nil, "v-%d", id)
			for range 50 {
				c.Set(key, val)
				got, ok := c.Get(key)
				if !ok || string(got) != string(val) {
					t.Errorf("Get(%s) = (%q, %v)", key, got, ok)
				}
			}
			c.Delete(key)
		}(i)
	}
	wg.Wait()
}
