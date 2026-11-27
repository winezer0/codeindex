package indexprogress

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestPublisherLifecycleAndRepeatedExecution(t *testing.T) {
	var events []Event
	publisher := newTestPublisher(func(event Event) { events = append(events, event) }, 0)
	first := publisher.Start(PhaseResolve, OperationResolveUnresolved, UnitOperations, 4, 2)
	first.Progress(2)
	first.Finish(nil, 4)
	second := publisher.Start(PhaseResolve, OperationResolveUnresolved, UnitOperations, 0, 2)
	second.Finish(context.DeadlineExceeded, 0)
	third := publisher.Start(PhaseResolve, OperationResolveUnresolved, UnitOperations, 0, 2)
	third.Finish(context.Canceled, 0)

	want := []Event{
		{Phase: PhaseResolve, Operation: OperationResolveUnresolved, Execution: 1, State: StateStarted, Total: 4, Unit: UnitOperations, Workers: 2},
		{Phase: PhaseResolve, Operation: OperationResolveUnresolved, Execution: 1, State: StateRunning, Completed: 2, Total: 4, Unit: UnitOperations, Workers: 2},
		{Phase: PhaseResolve, Operation: OperationResolveUnresolved, Execution: 1, State: StateCompleted, Completed: 4, Total: 4, Unit: UnitOperations, Workers: 2},
		{Phase: PhaseResolve, Operation: OperationResolveUnresolved, Execution: 2, State: StateStarted, Unit: UnitOperations, Workers: 2},
		{Phase: PhaseResolve, Operation: OperationResolveUnresolved, Execution: 2, State: StateFailed, Unit: UnitOperations, Workers: 2},
		{Phase: PhaseResolve, Operation: OperationResolveUnresolved, Execution: 3, State: StateStarted, Unit: UnitOperations, Workers: 2},
		{Phase: PhaseResolve, Operation: OperationResolveUnresolved, Execution: 3, State: StateCancelled, Unit: UnitOperations, Workers: 2},
	}
	if len(events) != len(want) {
		t.Fatalf("got %d events, want %d: %#v", len(events), len(want), events)
	}
	for i := range want {
		if !sameEvent(events[i], want[i]) {
			t.Errorf("event[%d] = %#v, want %#v", i, events[i], want[i])
		}
	}
	first.Finish(errors.New("late failure"), 4)
	if len(events) != len(want) {
		t.Fatalf("terminal event emitted more than once: got %d", len(events))
	}
}

func TestPublisherUnknownTotalAndFinalEventSurviveRateLimit(t *testing.T) {
	var events []Event
	publisher := newTestPublisher(func(event Event) { events = append(events, event) }, time.Hour)
	operation := publisher.Start(PhaseAudit, OperationAuditGraph, "", 0, 0)
	operation.Progress(3)
	operation.Finish(nil, 3)
	if len(events) != 2 {
		t.Fatalf("events = %#v, want start and terminal only", events)
	}
	if events[0].Total != 0 || events[1].Total != 0 {
		t.Fatalf("unknown total was changed: %#v", events)
	}
	if events[1].State != StateCompleted || events[1].Completed != 3 {
		t.Fatalf("terminal event = %#v", events[1])
	}
}

func TestPublisherHeartbeatRefreshesElapsedWithoutChangingProgress(t *testing.T) {
	interval := 20 * time.Millisecond
	events := make(chan Event, 4)
	publisher := newTestPublisher(func(event Event) { events <- event }, interval)
	operation := publisher.Start(PhaseAudit, OperationAuditGraph, UnitNodes, 0, 0)
	started := <-events
	if started.State != StateStarted {
		t.Fatalf("first event = %+v, want started", started)
	}
	select {
	case heartbeat := <-events:
		if heartbeat.State != StateRunning || heartbeat.Completed != started.Completed || heartbeat.Total != started.Total || heartbeat.Unit != started.Unit {
			t.Fatalf("heartbeat changed progress identity/counts: started=%+v heartbeat=%+v", started, heartbeat)
		}
		if heartbeat.Elapsed < interval {
			t.Fatalf("heartbeat elapsed = %s, want at least %s", heartbeat.Elapsed, interval)
		}
	case <-time.After(time.Second):
		t.Fatal("no elapsed heartbeat was emitted")
	}
	operation.Finish(nil, 0)
	terminal := <-events
	if terminal.State != StateCompleted || terminal.Completed != 0 || terminal.Total != 0 {
		t.Fatalf("terminal event changed progress: %+v", terminal)
	}
	select {
	case extra := <-events:
		t.Fatalf("event emitted after operation finished: %+v", extra)
	case <-time.After(3 * interval):
	}
}

func TestPublisherHeartbeatUsesLatestRateLimitedProgress(t *testing.T) {
	interval := 30 * time.Millisecond
	events := make(chan Event, 4)
	publisher := newTestPublisher(func(event Event) { events <- event }, interval)
	operation := publisher.Start(PhaseResolve, OperationResolvePendingDataflow, UnitFacts, 10, 1)
	<-events
	operation.Progress(4) // This count is newer than the last published event and is rate-limited.
	select {
	case heartbeat := <-events:
		if heartbeat.State != StateRunning || heartbeat.Completed != 4 || heartbeat.Total != 10 || heartbeat.Unit != UnitFacts {
			t.Fatalf("heartbeat did not carry the latest trusted count: %+v", heartbeat)
		}
	case <-time.After(time.Second):
		t.Fatal("no elapsed heartbeat was emitted")
	}
	operation.Finish(nil, 10)
	<-events
}

func TestPublisherHeartbeatAndConcurrentFinishKeepTerminalLast(t *testing.T) {
	var mu sync.Mutex
	var events []Event
	publisher := newTestPublisher(func(event Event) {
		mu.Lock()
		events = append(events, event)
		mu.Unlock()
	}, time.Millisecond)
	operation := publisher.Start(PhaseResolve, OperationResolveCrossRepo, UnitOperations, 100, 2)
	var progress sync.WaitGroup
	progress.Add(1)
	go func() {
		defer progress.Done()
		for count := 1; count <= 100; count++ {
			operation.Progress(count)
		}
	}()
	time.Sleep(2 * time.Millisecond)
	operation.Finish(nil, 100)
	progress.Wait()
	time.Sleep(3 * time.Millisecond)

	mu.Lock()
	defer mu.Unlock()
	terminal := 0
	for i, event := range events {
		if event.State == StateCompleted || event.State == StateFailed || event.State == StateCancelled {
			terminal++
			if i != len(events)-1 {
				t.Fatalf("event emitted after terminal state: %+v", events[i:])
			}
		}
	}
	if terminal != 1 {
		t.Fatalf("terminal event count = %d, events=%+v", terminal, events)
	}
}

func TestPublisherForwardsWorkerEventsWithoutChangingIdentity(t *testing.T) {
	var events []Event
	publisher := newTestPublisher(func(event Event) { events = append(events, event) }, 0)
	event := Event{Phase: PhaseParse, Operation: OperationParseFiles, Execution: 3,
		State: StateRunning, Completed: 9, Total: 20, Unit: UnitFiles, Workers: 4}
	publisher.Forward(event)
	if len(events) != 1 || !sameEvent(events[0], event) {
		t.Fatalf("forwarded event = %#v, want %#v", events, event)
	}
	next := publisher.Start(PhaseParse, OperationParseFiles, UnitFiles, 1, 1)
	if next.event.Execution != 4 {
		t.Fatalf("next local execution = %d, want 4", next.event.Execution)
	}
}

func TestEventContractSerializesUnknownTotalExplicitly(t *testing.T) {
	encoded, err := json.Marshal(Event{Phase: PhaseResolve, Operation: OperationResolveCrossRepo, Execution: 2,
		State: StateRunning, Completed: 5, Total: 0, Unit: UnitFacts})
	if err != nil {
		t.Fatal(err)
	}
	var payload map[string]any
	if err := json.Unmarshal(encoded, &payload); err != nil {
		t.Fatal(err)
	}
	if payload["phase"] != PhaseResolve || payload["operation"] != OperationResolveCrossRepo ||
		payload["execution"] != float64(2) || payload["state"] != string(StateRunning) ||
		payload["completed"] != float64(5) || payload["total"] != float64(0) {
		t.Fatalf("progress JSON does not preserve operation identity/unknown total: %s", encoded)
	}
}

func TestPublisherSerializesConcurrentProgress(t *testing.T) {
	var mu sync.Mutex
	var events []Event
	publisher := newTestPublisher(func(event Event) {
		mu.Lock()
		events = append(events, event)
		mu.Unlock()
	}, 0)
	operation := publisher.Start(PhaseParse, OperationParseFiles, UnitFiles, 100, 8)
	var workers sync.WaitGroup
	for completed := 1; completed <= 100; completed++ {
		workers.Add(1)
		go func(value int) {
			defer workers.Done()
			operation.Progress(value)
		}(completed)
	}
	workers.Wait()
	operation.Finish(nil, 100)
	mu.Lock()
	defer mu.Unlock()
	if events[0].State != StateStarted || events[len(events)-1].State != StateCompleted {
		t.Fatalf("event bounds = %#v, %#v", events[0], events[len(events)-1])
	}
	previous := 0
	for _, event := range events[1:] {
		if event.Completed < previous {
			t.Fatalf("progress moved backwards: %#v after %d", event, previous)
		}
		previous = event.Completed
	}
	if previous != 100 {
		t.Fatalf("final completed = %d, want 100", previous)
	}
}

func newTestPublisher(emit func(Event), interval time.Duration) *Publisher {
	publisher := NewPublisher(emit)
	publisher.interval = interval
	return publisher
}

func sameEvent(got, want Event) bool {
	return got.Phase == want.Phase && got.Operation == want.Operation && got.Execution == want.Execution &&
		got.State == want.State && got.Completed == want.Completed && got.Total == want.Total &&
		got.Unit == want.Unit && got.Workers == want.Workers
}
