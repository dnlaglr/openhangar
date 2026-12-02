package store

import (
	"sync"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
)

const subBuffer = 256

type bus struct {
	mu   sync.Mutex
	subs map[*Sub]struct{}
}

type Sub struct {
	bus *bus
	ch  chan *v1.Event
}

func (s *Store) Subscribe() *Sub {
	sub := &Sub{bus: &s.bus, ch: make(chan *v1.Event, subBuffer)}

	s.bus.mu.Lock()
	defer s.bus.mu.Unlock()

	if s.bus.subs == nil {
		s.bus.subs = map[*Sub]struct{}{}
	}
	s.bus.subs[sub] = struct{}{}

	return sub
}

func (sub *Sub) Events() <-chan *v1.Event {
	return sub.ch
}

func (sub *Sub) Close() {
	sub.bus.mu.Lock()
	defer sub.bus.mu.Unlock()

	sub.bus.remove(sub)
}

func (b *bus) remove(sub *Sub) {
	if _, ok := b.subs[sub]; ok {
		delete(b.subs, sub)
		close(sub.ch)
	}
}

func (b *bus) publish(events []*v1.Event) {
	b.mu.Lock()
	defer b.mu.Unlock()

	for sub := range b.subs {
		if !sub.offer(events) {
			b.remove(sub)
		}
	}
}

func (sub *Sub) offer(events []*v1.Event) bool {
	for _, e := range events {
		select {
		case sub.ch <- e:
		default:
			return false
		}
	}

	return true
}
