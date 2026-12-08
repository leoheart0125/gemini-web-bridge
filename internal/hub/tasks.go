package hub

import (
	"sort"
	"sync"
	"time"

	"github.com/kenneth/gemini-web-bridge/internal/protocol"
)

const (
	// DefaultMaxCompletedTasks is the maximum number of terminal tasks retained in memory.
	DefaultMaxCompletedTasks = 100

	// DefaultTaskTTL is the retention period for terminal tasks before eviction.
	DefaultTaskTTL = 2 * time.Hour
)

// TaskRecord tracks the lifecycle and output of an asynchronous long-running task.
type TaskRecord struct {
	TaskID          string              `json:"task_id"`
	RequestID       string              `json:"request_id,omitempty"`
	TabID           int                 `json:"tab_id,omitempty"`
	Status          protocol.TaskStatus `json:"status"`
	ProgressHint    string              `json:"progress_hint,omitempty"`
	Reply           string              `json:"reply,omitempty"`
	ConversationURL string              `json:"conversation_url,omitempty"`
	DurationMS      int64               `json:"duration_ms,omitempty"`
	Error           *protocol.ErrorBody `json:"error,omitempty"`
	CreatedAt       time.Time           `json:"created_at"`
	UpdatedAt       time.Time           `json:"updated_at"`
	CompletedAt     time.Time           `json:"completed_at,omitempty"`
}

func (r *TaskRecord) clone() *TaskRecord {
	if r == nil {
		return nil
	}
	cp := *r
	if r.Error != nil {
		errCopy := *r.Error
		cp.Error = &errCopy
	}
	return &cp
}

func isTerminalStatus(s protocol.TaskStatus) bool {
	return s == protocol.TaskCompleted || s == protocol.TaskFailed || s == protocol.TaskAborted
}

// TaskStore stores async task records in memory with bounded terminal capacity and TTL eviction.
type TaskStore struct {
	mu          sync.Mutex
	tasks       map[string]*TaskRecord
	byRequestID map[string]string
	maxTerminal int
	ttl         time.Duration
	now         func() time.Time
}

// NewTaskStore creates a TaskStore with the standard 100-task cap and 2-hour TTL.
func NewTaskStore() *TaskStore {
	return NewTaskStoreWithOptions(DefaultMaxCompletedTasks, DefaultTaskTTL, time.Now)
}

// NewTaskStoreWithOptions creates a TaskStore with custom limits and clock (useful for testing).
func NewTaskStoreWithOptions(maxTerminal int, ttl time.Duration, nowFn func() time.Time) *TaskStore {
	if maxTerminal <= 0 {
		maxTerminal = DefaultMaxCompletedTasks
	}
	if ttl <= 0 {
		ttl = DefaultTaskTTL
	}
	if nowFn == nil {
		nowFn = time.Now
	}
	return &TaskStore{
		tasks:       make(map[string]*TaskRecord),
		byRequestID: make(map[string]string),
		maxTerminal: maxTerminal,
		ttl:         ttl,
		now:         nowFn,
	}
}

// Create registers a new task in running state.
func (s *TaskStore) Create(taskID, requestID string, tabID int) *TaskRecord {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneLocked()
	now := s.now()
	rec := &TaskRecord{
		TaskID:    taskID,
		RequestID: requestID,
		TabID:     tabID,
		Status:    protocol.TaskRunning,
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.tasks[taskID] = rec
	if requestID != "" {
		s.byRequestID[requestID] = taskID
	}
	return rec.clone()
}

// UpdateTabID records the bound tab ID once the extension ACKs the task.
func (s *TaskStore) UpdateTabID(taskID string, tabID int) {
	if tabID <= 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if rec, ok := s.tasks[taskID]; ok {
		rec.TabID = tabID
		rec.UpdatedAt = s.now()
	}
}

// UpdateProgress updates a non-terminal task's progress hint, status, or plan summary.
func (s *TaskStore) UpdateProgress(taskID string, p protocol.TaskProgressPayload) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.tasks[taskID]
	if !ok || isTerminalStatus(rec.Status) {
		return
	}
	if p.TabID > 0 {
		rec.TabID = p.TabID
	}
	if p.Status == protocol.TaskAwaitingConfirmation || p.Status == protocol.TaskRunning {
		rec.Status = p.Status
	} else if p.Stage == string(protocol.TaskAwaitingConfirmation) {
		rec.Status = protocol.TaskAwaitingConfirmation
	}
	if p.ProgressHint != "" {
		rec.ProgressHint = p.ProgressHint
	} else if p.Stage != "" {
		rec.ProgressHint = p.Stage
	}
	if p.Reply != "" {
		rec.Reply = p.Reply
	}
	rec.UpdatedAt = s.now()
}

// Complete marks a task completed and enforces capacity/TTL limits.
func (s *TaskStore) Complete(taskID string, p protocol.TaskCompletedPayload) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.tasks[taskID]
	if !ok {
		return
	}
	if isTerminalStatus(rec.Status) {
		return
	}
	now := s.now()
	if p.TabID > 0 {
		rec.TabID = p.TabID
	}
	rec.Status = protocol.TaskCompleted
	rec.Reply = p.Reply
	rec.ConversationURL = p.ConversationURL
	rec.DurationMS = p.DurationMS
	rec.Error = nil
	rec.UpdatedAt = now
	rec.CompletedAt = now
	s.pruneLocked()
}

// Fail marks a task failed with errBody and enforces capacity/TTL limits.
func (s *TaskStore) Fail(taskID string, errBody *protocol.ErrorBody) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.tasks[taskID]
	if !ok {
		return
	}
	if isTerminalStatus(rec.Status) {
		return
	}
	now := s.now()
	rec.Status = protocol.TaskFailed
	if errBody != nil {
		cp := *errBody
		rec.Error = &cp
	} else {
		rec.Error = protocol.NewError(protocol.ErrInternal, "task failed without error details")
	}
	rec.UpdatedAt = now
	rec.CompletedAt = now
	s.pruneLocked()
}

// Abort marks a task aborted and enforces capacity/TTL limits.
func (s *TaskStore) Abort(taskID string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.tasks[taskID]
	if !ok {
		return
	}
	if isTerminalStatus(rec.Status) {
		return
	}
	now := s.now()
	rec.Status = protocol.TaskAborted
	rec.UpdatedAt = now
	rec.CompletedAt = now
	s.pruneLocked()
}

// Get returns a copy of the task record or TASK_NOT_FOUND if missing or expired.
func (s *TaskStore) Get(taskID string) (*TaskRecord, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.pruneLocked()
	rec, ok := s.tasks[taskID]
	if !ok {
		return nil, protocol.NewError(protocol.ErrTaskNotFound, "task not found or expired: "+taskID)
	}
	return rec.clone(), nil
}

// FindByRequestID resolves a task ID from its associated chat.send request ID.
func (s *TaskStore) FindByRequestID(requestID string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	taskID, ok := s.byRequestID[requestID]
	return taskID, ok
}

// Prune removes expired and over-capacity terminal tasks.
func (s *TaskStore) Prune() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pruneLocked()
}

func (s *TaskStore) pruneLocked() {
	now := s.now()
	terminal := make([]*TaskRecord, 0, len(s.tasks))

	for id, rec := range s.tasks {
		if !isTerminalStatus(rec.Status) {
			continue
		}
		if !rec.CompletedAt.IsZero() && now.Sub(rec.CompletedAt) >= s.ttl {
			s.deleteLocked(id, rec)
			continue
		}
		terminal = append(terminal, rec)
	}

	if len(terminal) <= s.maxTerminal {
		return
	}

	sort.Slice(terminal, func(i, j int) bool {
		if !terminal[i].CompletedAt.Equal(terminal[j].CompletedAt) {
			return terminal[i].CompletedAt.Before(terminal[j].CompletedAt)
		}
		if !terminal[i].CreatedAt.Equal(terminal[j].CreatedAt) {
			return terminal[i].CreatedAt.Before(terminal[j].CreatedAt)
		}
		return terminal[i].TaskID < terminal[j].TaskID
	})

	excess := len(terminal) - s.maxTerminal
	for i := 0; i < excess; i++ {
		s.deleteLocked(terminal[i].TaskID, terminal[i])
	}
}

func (s *TaskStore) deleteLocked(id string, rec *TaskRecord) {
	delete(s.tasks, id)
	if rec.RequestID != "" && s.byRequestID[rec.RequestID] == id {
		delete(s.byRequestID, rec.RequestID)
	}
}
