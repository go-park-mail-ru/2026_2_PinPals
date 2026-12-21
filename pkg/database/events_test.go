package database

import (
	"sync"
	"testing"
)

func TestEventsIsolationAndBackpressure(t *testing.T) {
	e := Events{users: make(map[int]map[chan int64]struct{})}
	if _, _, err := e.Subscribe(1); err == nil {
		t.Fatal("listener is offline")
	}
	e.ready = true
	slow, stop, err := e.Subscribe(1)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	other, done, err := e.Subscribe(2)
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	for i := 0; i <= cap(slow); i++ {
		e.publish(1, int64(i+1))
	}
	for range cap(slow) {
		<-slow
	}
	if _, ok := <-slow; ok {
		t.Fatal("subscriber not disconnected")
	}
	select {
	case <-other:
		t.Fatal("cross-account event")
	default:
	}
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, unsubscribe, err := e.Subscribe(2)
			if err == nil {
				e.publish(2, 1)
				unsubscribe()
			}
		}()
	}
	wg.Wait()
	e.disconnect()
	if len(e.users) != 0 {
		t.Fatal("subscriber leak")
	}
}
