package store

import (
	"testing"

	v1 "github.com/dnlaglr/openhangar/gen/go/hangar/v1"
)

func TestBusDropsSlowSubscriber(t *testing.T) {
	s, _ := openTemp(t)
	sub := s.Subscribe()

	events := make([]*v1.Event, subBuffer+1)
	for i := range events {
		events[i] = &v1.Event{Seq: int64(i + 1)}
	}
	s.bus.publish(events)

	for range subBuffer {
		<-sub.Events()
	}
	if _, ok := <-sub.Events(); ok {
		t.Fatal("slow subscriber was not dropped")
	}
}
