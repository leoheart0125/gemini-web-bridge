package hub

import (
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/kenneth/gemini-web-bridge/internal/protocol"
)

func TestTaskStoreLifecycleAndNotFound(t *testing.T) {
	store := NewTaskStore()

	if _, err := store.Get("missing-id"); err == nil {
		t.Fatal("expected error for missing task")
	} else {
		var eb *protocol.ErrorBody
		if !errors.As(err, &eb) || eb.Code != protocol.ErrTaskNotFound {
			t.Fatalf("expected TASK_NOT_FOUND, got %v", err)
		}
	}

	store.Create("t1", "r1", 10)
	store.UpdateProgress("t1", protocol.TaskProgressPayload{
		Status:       protocol.TaskAwaitingConfirmation,
		ProgressHint: "Research plan ready",
		Reply:        "Step 1: Search...",
	})

	rec, err := store.Get("t1")
	if err != nil {
		t.Fatalf("Get t1 failed: %v", err)
	}
	if rec.Status != protocol.TaskAwaitingConfirmation || rec.ProgressHint != "Research plan ready" || rec.Reply != "Step 1: Search..." {
		t.Fatalf("unexpected awaiting_confirmation record: %+v", rec)
	}

	store.Complete("t1", protocol.TaskCompletedPayload{
		Reply:           "# Final Report",
		ConversationURL: "https://gemini.google.com/app/abc",
		DurationMS:      4200,
	})
	rec, err = store.Get("t1")
	if err != nil {
		t.Fatalf("Get completed t1 failed: %v", err)
	}
	if rec.Status != protocol.TaskCompleted || rec.Reply != "# Final Report" || rec.DurationMS != 4200 {
		t.Fatalf("unexpected completed record: %+v", rec)
	}
}

func TestTaskStoreMax100CompletedCap(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	store := NewTaskStoreWithOptions(DefaultMaxCompletedTasks, DefaultTaskTTL, func() time.Time { return now })

	// Create one long-running task that must not be evicted by terminal cap.
	store.Create("active-task", "req-active", 1)

	for i := 0; i < 105; i++ {
		now = now.Add(time.Second)
		id := fmt.Sprintf("task-%03d", i)
		store.Create(id, "req-"+id, 1)
		store.Complete(id, protocol.TaskCompletedPayload{Reply: "done"})
	}

	if _, err := store.Get("active-task"); err != nil {
		t.Fatalf("expected active-task to survive completed cap, got %v", err)
	}

	for i := 0; i < 5; i++ {
		id := fmt.Sprintf("task-%03d", i)
		_, err := store.Get(id)
		var eb *protocol.ErrorBody
		if !errors.As(err, &eb) || eb.Code != protocol.ErrTaskNotFound {
			t.Fatalf("expected oldest task %s to be evicted, got err=%v", id, err)
		}
	}

	for i := 5; i < 105; i++ {
		id := fmt.Sprintf("task-%03d", i)
		if _, err := store.Get(id); err != nil {
			t.Fatalf("expected task %s to be retained, got %v", id, err)
		}
	}
}

func TestTaskStoreTTLEviction(t *testing.T) {
	now := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	store := NewTaskStoreWithOptions(DefaultMaxCompletedTasks, DefaultTaskTTL, func() time.Time { return now })

	store.Create("running-task", "req-run", 1)
	store.Create("done-task", "req-done", 1)
	store.Complete("done-task", protocol.TaskCompletedPayload{Reply: "ok"})

	now = now.Add(DefaultTaskTTL - time.Second)
	if _, err := store.Get("done-task"); err != nil {
		t.Fatalf("expected done-task before 2h TTL, got %v", err)
	}

	now = now.Add(time.Second)
	_, err := store.Get("done-task")
	var eb *protocol.ErrorBody
	if !errors.As(err, &eb) || eb.Code != protocol.ErrTaskNotFound {
		t.Fatalf("expected TASK_NOT_FOUND after 2h TTL, got %v", err)
	}

	if _, err := store.Get("running-task"); err != nil {
		t.Fatalf("expected running-task not to expire via completion TTL, got %v", err)
	}
}
