package main

import (
	"path/filepath"
	"sync"
	"testing"
)

func TestConcurrentFirstStartSharesOneKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "api.key")
	var wg sync.WaitGroup
	keys := make(chan string, 8)
	for i := 0; i < cap(keys); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			key, err := storedKey(path)
			if err != nil {
				t.Error(err)
				return
			}
			keys <- key
		}()
	}
	wg.Wait()
	close(keys)
	expected, err := storedKey(path)
	if err != nil || len(expected) != 64 {
		t.Fatal("invalid persisted key", err)
	}
	for key := range keys {
		if key != expected {
			t.Fatal("keys differed across first starts")
		}
	}
}
