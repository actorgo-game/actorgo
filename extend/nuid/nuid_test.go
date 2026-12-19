package cnuid

import (
	"sync"
	"testing"
)

func TestConcurrentNUID(t *testing.T) {
	var seen sync.Map
	var wg sync.WaitGroup
	for range 16 {
		wg.Go(func() {
			for range 1024 {
				if _, duplicate := seen.LoadOrStore(Next(), struct{}{}); duplicate {
					t.Error("duplicate NUID")
					return
				}
			}
		})
	}
	wg.Wait()
}

func BenchmarkNUID(b *testing.B) {
	for i := 0; i < b.N; i++ {
		Next()
	}
}
