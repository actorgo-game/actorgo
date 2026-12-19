package cactor

import (
	"sync"
	"testing"

	cfacade "github.com/actorgo-game/actorgo/facade"
)

type panicOnStopActor struct{ Base }

func (a *panicOnStopActor) OnInit() {
	a.Event().Register("test", func(cfacade.IEventData) {})
}

func (*panicOnStopActor) OnStop() { panic("test OnStop failure") }

func TestOnStopPanicStillCleansUp(t *testing.T) {
	system := NewSystem()
	actor := &panicOnStopActor{}
	if _, err := system.CreateActor("test", actor); err != nil {
		t.Fatal(err)
	}
	system.Stop()

	if subs, ok := system.actorEventMap.Load("test"); ok {
		if _, found := subs.(*sync.Map).Load(actor.Path()); found {
			t.Fatal("event subscription retained after OnStop panic")
		}
	}
}
