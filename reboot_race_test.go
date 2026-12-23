package ants_test

import (
	"sync"
	"testing"
	"time"

	"github.com/panjf2000/ants/v2"
	"github.com/stretchr/testify/require"
)

// TestRebootReleaseRace reproduces #405: Reboot publishes OPENED via CAS
// before resetting allDone/once and respawning the purge/ticktock
// goroutines, so a concurrent Release can land in between. When it does,
// the pool ends up CLOSED with a fresh, never-closed allDone channel and
// leaked purge/ticktock goroutines; the next Reboot then blocks forever on
// <-p.allDone. The unsynchronized writes to allDone/once/stopPurge/
// stopTicktock are also data races (run with -race).
func TestRebootReleaseRace(t *testing.T) {
	for i := 0; i < 200; i++ {
		p, err := ants.NewPool(10)
		require.NoError(t, err)

		var wg sync.WaitGroup
		wg.Add(1)
		require.NoError(t, p.Submit(func() { wg.Done() }))
		wg.Wait()
		p.Release()

		var race sync.WaitGroup
		race.Add(2)
		go func() { defer race.Done(); p.Reboot() }()
		go func() { defer race.Done(); p.Release() }()
		race.Wait()

		// Settle: whichever won, bring the pool to a known state.
		p.Release()
		done := make(chan struct{})
		go func() { defer close(done); p.Reboot() }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("iteration %d: Reboot deadlocked, pool stuck CLOSED with a fresh allDone channel (#405)", i)
		}

		// The pool must be usable now.
		var wg2 sync.WaitGroup
		wg2.Add(1)
		require.NoError(t, p.Submit(func() { wg2.Done() }), "iteration %d: pool should be usable after Reboot", i)
		wg2.Wait()
		p.Release()
	}
}
