package cactor

import (
	"sync"

	cfacade "github.com/actorgo-game/actorgo/facade"
)

// actorChild owns the runtime children of one top-level Actor.
type actorChild struct {
	thisActor   *Actor
	childActors *sync.Map // key:childActorID, value:*actor
}

func newChild(thisActor *Actor) actorChild {
	return actorChild{
		thisActor:   thisActor,
		childActors: &sync.Map{},
	}
}

func (p *actorChild) onStop() {
	p.childActors.Range(func(key, value any) bool {
		if childActor, ok := value.(*Actor); ok {
			childActor.Exit()
		}
		return true
	})

	p.childActors.Clear()
}

// Create starts a dynamic child and waits until its OnInit completes.
func (p *actorChild) Create(childID string, handler cfacade.IActorHandler) (cfacade.IActor, error) {
	if p.thisActor.path.IsChild() {
		return nil, ErrForbiddenCreateChildActor
	}

	return p.thisActor.system.createActor(p.thisActor, childID, handler)
}

// Get returns a child by its ID.
func (p *actorChild) Get(childID string) (cfacade.IActor, bool) {
	return p.GetActor(childID)
}

func (p *actorChild) GetActor(childID string) (*Actor, bool) {
	if actorValue, ok := p.childActors.Load(childID); ok {
		actor, found := actorValue.(*Actor)
		return actor, found
	}

	return nil, false
}

// Remove detaches the child immediately and requests an orderly exit.
func (p *actorChild) Remove(childID string) {
	if child, ok := p.childActors.LoadAndDelete(childID); ok {
		child.(*Actor).Exit()
	}
}

// Each visits the currently registered children.
func (p *actorChild) Each(fn func(cfacade.IActor)) {
	p.childActors.Range(func(key, value any) bool {
		if actor, found := value.(*Actor); found {
			fn(actor)
		}
		return true
	})
}
