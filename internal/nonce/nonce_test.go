package nonce

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

var counter int64

func uniqueNonce(label string) []byte {
	id := atomic.AddInt64(&counter, 1)
	return []byte(fmt.Sprintf("%s-%d", label, id))
}

func TestFirstUseOfNonceIsAccepted(t *testing.T) {
	n := uniqueNonce("first-use")
	if !Check(n) {
		t.Fatal("expected first use to be accepted")
	}
}

func TestFirstUseRecordsTheNonce(t *testing.T) {
	n := uniqueNonce("records")
	Check(n)
	mu.Lock()
	_, ok := seen[string(n)]
	mu.Unlock()
	if !ok {
		t.Fatal("expected nonce to be recorded")
	}
}

func TestReplayedNonceWithinWindowIsRejected(t *testing.T) {
	n := uniqueNonce("replay")
	if !Check(n) {
		t.Fatal("expected first check to accept")
	}
	if Check(n) {
		t.Fatal("expected replay to be rejected")
	}
}

func TestDistinctNoncesAreEachAccepted(t *testing.T) {
	n1 := uniqueNonce("distinct-1")
	n2 := uniqueNonce("distinct-2")
	if !Check(n1) || !Check(n2) {
		t.Fatal("expected both distinct nonces to be accepted")
	}
}

func TestReplayExactlyAtExpirationBoundaryIsStillRejected(t *testing.T) {
	n := uniqueNonce("boundary")
	if !checkAt(n, 1000.0) {
		t.Fatal("expected first check to accept")
	}
	if checkAt(n, 1000.0+ExpirationSecs) {
		t.Fatal("expected boundary replay to be rejected")
	}
}

func TestNonceIsAcceptedAgainOncePastExpirationWindow(t *testing.T) {
	n := uniqueNonce("past-window")
	if !checkAt(n, 1000.0) {
		t.Fatal("expected first check to accept")
	}
	if !checkAt(n, 1000.0+ExpirationSecs+0.001) {
		t.Fatal("expected check past expiration to accept")
	}
}

func TestExpiredEntriesArePurgedWhileCheckingDifferentNonce(t *testing.T) {
	n1 := uniqueNonce("purge-1")
	n2 := uniqueNonce("purge-2")
	checkAt(n1, 1000.0)
	checkAt(n2, 1000.0+ExpirationSecs+1.0)

	mu.Lock()
	_, ok1 := seen[string(n1)]
	_, ok2 := seen[string(n2)]
	mu.Unlock()
	if ok1 {
		t.Fatal("expected expired n1 to be purged")
	}
	if !ok2 {
		t.Fatal("expected n2 to remain")
	}
}

func TestRejectedReplayDoesNotRefreshRecordedTime(t *testing.T) {
	n := uniqueNonce("no-refresh")
	checkAt(n, 1000.0)
	if checkAt(n, 1100.0) {
		t.Fatal("expected replay to be rejected")
	}
	mu.Lock()
	got := seen[string(n)]
	mu.Unlock()
	if got != 1000.0 {
		t.Fatalf("expected recorded time to stay 1000.0, got %v", got)
	}
}

func TestConcurrentCallsWithSameNonceAcceptExactlyOnce(t *testing.T) {
	n := uniqueNonce("concurrent")
	const threadCount = 8
	var wg sync.WaitGroup
	var barrier sync.WaitGroup
	barrier.Add(1)
	results := make([]bool, threadCount)
	for i := 0; i < threadCount; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			barrier.Wait()
			results[i] = Check(n)
		}(i)
	}
	barrier.Done()
	wg.Wait()

	accepted, rejected := 0, 0
	for _, r := range results {
		if r {
			accepted++
		} else {
			rejected++
		}
	}
	if accepted != 1 || rejected != threadCount-1 {
		t.Fatalf("expected exactly 1 accepted and %d rejected, got %d accepted %d rejected", threadCount-1, accepted, rejected)
	}
}
