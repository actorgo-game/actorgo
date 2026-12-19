package cactor

import (
	"sync/atomic"
	"testing"
	"testing/synctest"

	cfacade "github.com/actorgo-game/actorgo/facade"
)

type creationProbe struct {
	Base
	init func()
	stop func()
}

func (p *creationProbe) OnInit() { p.init() }

func (p *creationProbe) OnStop() {
	if p.stop != nil {
		p.stop()
	}
}

func TestFailedInitReleasesWaiterBeforeOnStopReturns(t *testing.T) {
	ensureGlobalTimer()
	synctest.Test(t, func(t *testing.T) {
		system := NewSystem()
		defer system.Stop()
		fail, release := make(chan struct{}), make(chan struct{})
		actor := &creationProbe{
			init: func() { <-fail; panic("initialization failed") },
			stop: func() { <-release },
		}
		var firstErr error
		var firstReturned bool
		go func() {
			_, firstErr = system.CreateActor("id", actor)
			firstReturned = true
		}()
		synctest.Wait()
		var err error
		var registered bool
		go func() {
			_, err = system.CreateActor("id", &Base{})
			_, registered = system.GetActor("id")
		}()
		synctest.Wait()
		close(fail)
		synctest.Wait()
		if err == nil || err != actor.initErr || registered {
			t.Errorf("waiter before OnStop returned: error=%v, still registered=%v", err, registered)
		}
		if firstReturned {
			t.Error("first creator returned before OnStop completed")
		}
		close(release)
		synctest.Wait()
		if !firstReturned || firstErr != err {
			t.Fatalf("first creator after OnStop: returned=%v, error=%v, want %v", firstReturned, firstErr, err)
		}
	})
}

func TestConcurrentActorCreation(t *testing.T) {
	ensureGlobalTimer() // Keep the shared timer outside the test bubble.
	synctest.Test(t, func(t *testing.T) {
		system := NewSystem()
		defer system.Stop()
		parent := &Base{}
		if _, err := system.CreateActor("parent", parent); err != nil {
			t.Fatal(err)
		}
		child := &creationProbe{}
		child.init = func() { child.Exit() }
		if _, err := parent.Child().Create("exiting", child); err != ErrActorStopping {
			t.Fatalf("child exited during initialization, got %v", err)
		}
		for id, create := range map[string]func(string, cfacade.IActorHandler) (cfacade.IActor, error){
			"actor": system.CreateActor,
			"child": parent.Child().Create,
		} {
			// A failed initialization must also leave the ID available for retry.
			for _, fail := range []bool{true, false} {
				release := make(chan struct{})
				var calls atomic.Int32
				init := func() {
					calls.Add(1)
					<-release
					if fail {
						panic("initialization failed")
					}
				}
				var actors [8]cfacade.IActor
				var errs [len(actors)]error
				for i := range actors {
					go func() { actors[i], errs[i] = create(id, &creationProbe{init: init}) }()
				}
				synctest.Wait()
				close(release)
				synctest.Wait()

				for i, actor := range actors {
					if actor != nil {
						actor.Exit()
					}
					if actor != actors[0] || errs[i] != errs[0] {
						t.Errorf("%s caller %d received a different instance or initialization error", id, i)
					}
				}
				if calls.Load() != 1 || (actors[0] == nil) != fail || (errs[0] != nil) != fail {
					t.Fatalf("%s: fail=%v, OnInit calls=%d, error=%v", id, fail, calls.Load(), errs[0])
				}
				if !fail {
					if next, err := create(id, &Base{}); err == nil && next == actors[0] {
						t.Fatalf("%s returned an exiting instance", id)
					}
				}
			}
		}
	})
}

func TestChildReplacedDuringInit(t *testing.T) {
	ensureGlobalTimer()
	synctest.Test(t, func(t *testing.T) {
		system := NewSystem()
		defer system.Stop()
		parent := &Base{}
		if _, err := system.CreateActor("parent", parent); err != nil {
			t.Fatal(err)
		}
		children := parent.Child()
		release := make(chan struct{})
		for range 2 {
			go func() {
				child, err := children.Create("id", &creationProbe{init: func() { <-release }})
				if child != nil || err != ErrActorStopping {
					t.Errorf("replaced child returned %v, %v", child, err)
				}
			}()
		}
		synctest.Wait()
		children.Remove("id")
		replacement, err := children.Create("id", &Base{})
		close(release)
		synctest.Wait()
		if current, ok := children.Get("id"); err != nil || !ok || current != replacement {
			t.Fatal("replacement lost after original child stopped")
		}
	})
}

func TestActorCreationDuringStop(t *testing.T) {
	ensureGlobalTimer()
	synctest.Test(t, func(t *testing.T) {
		system := NewSystem()
		release := make(chan struct{})
		parent := &creationProbe{init: func() { <-release }}
		var createErr error
		go func() { _, createErr = system.CreateActor("parent", parent) }()
		synctest.Wait()
		go system.Stop()
		synctest.Wait()

		for _, id := range []string{"parent", "late"} {
			if actor, err := system.CreateActor(id, &Base{}); err == nil {
				actor.Exit()
				t.Errorf("accepted %s during shutdown", id)
			}
		}
		close(release)
		synctest.Wait()
		if createErr != ErrActorStopping {
			t.Fatalf("creation interrupted by shutdown returned %v", createErr)
		}
		if child, err := parent.Child().Create("late", &Base{}); err == nil {
			child.Exit()
			t.Error("stopped parent accepted a child")
		}
	})
}
