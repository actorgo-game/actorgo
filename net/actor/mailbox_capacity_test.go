package cactor_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	actorgo "github.com/actorgo-game/actorgo"
	cfacade "github.com/actorgo-game/actorgo/facade"
	cactor "github.com/actorgo-game/actorgo/net/actor"
	cproto "github.com/actorgo-game/actorgo/net/proto"
	cprofile "github.com/actorgo-game/actorgo/profile"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type limitedMailboxNode struct{ childShareTestNode }

const testMailboxSize = 4

func (limitedMailboxNode) Settings() cfacade.ProfileJSON {
	return cprofile.Wrap(map[string]any{"actor_mailbox_size": testMailboxSize})
}

func TestMailboxCapacity(t *testing.T) {
	app := actorgo.NewAppNode(limitedMailboxNode{}, actorgo.Standalone)
	system := app.ActorSystem().(*cactor.Component)
	system.Set(app)
	system.Init()
	t.Cleanup(system.OnStop)

	for _, id := range []string{"parent", "child"} {
		actor := &lifecycleActor{entered: make(chan struct{}), release: make(chan struct{}), notifyErr: make(chan error, 64)}
		create := system.CreateActor
		if id == "child" {
			parent, _ := system.GetActor("parent")
			create = parent.Child().Create
		}
		if _, err := create(id, actor); err != nil {
			t.Fatal(err)
		}

		target := actor.PathString()
		release := sync.OnceFunc(func() { close(actor.release) })
		defer release()
		go system.InvokeTarget(nil, target, lifecycleRequestMethod, wrapperspb.String("first"))
		select {
		case <-actor.entered:
		case <-time.After(time.Second):
			t.Fatal("handler did not start")
		}

		var accepted atomic.Int32
		var wg sync.WaitGroup
		for range 64 {
			wg.Go(func() {
				result := system.NotifyTarget(nil, target, lifecycleNotifyMethod, wrapperspb.String("notify"))
				if result.OK() {
					accepted.Add(1)
				} else if result.Code != int32(cproto.StatusCode_STATUS_RESOURCE_EXHAUSTED) {
					t.Errorf("unexpected rejection: %v", result)
				}
			})
		}
		wg.Wait()
		if accepted.Load() != testMailboxSize {
			t.Fatalf("%s accepted %d messages", id, accepted.Load())
		}
		if result := system.InvokeTarget(nil, target, lifecycleRequestMethod, wrapperspb.String("second")); result.Code != int32(cproto.StatusCode_STATUS_RESOURCE_EXHAUSTED) {
			t.Fatalf("%s full mailbox returned %v", id, result)
		}
		release()
		for range testMailboxSize {
			select {
			case <-time.After(time.Second):
				t.Fatal("mailbox did not drain")
			case err := <-actor.notifyErr:
				if err != nil {
					t.Fatal(err)
				}
			}
		}
		if result := system.InvokeTarget(nil, target, lifecycleBarrierMethod, wrapperspb.String("barrier")); !result.OK() || actor.secondRun.Load() != 0 || len(actor.notifyErr) != 0 {
			t.Fatalf("%s did not recover or executed a rejected message: %v", id, result)
		}
	}
}
