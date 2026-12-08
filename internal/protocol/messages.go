package protocol

import (
	"encoding/json"
	"fmt"
)

// MessageType identifies the WebSocket envelope category.
type MessageType string

const (
	TypeAuth     MessageType = "auth"
	TypeRequest  MessageType = "request"
	TypeResponse MessageType = "response"
	TypeEvent    MessageType = "event"
	TypePing     MessageType = "ping"
	TypePong     MessageType = "pong"
)

// Standard WebSocket / MCP actions.
const (
	ActionAuthVerify    = "auth.verify"
	ActionStateSync     = "state.sync"
	ActionStatusGet     = "status.get"
	ActionChatSend      = "chat.send"
	ActionChatAbort     = "chat.abort"
	ActionChatRead      = "chat.read"
	ActionTaskProgress  = "task.progress"
	ActionTaskCompleted = "task.completed"
	ActionTaskFailed    = "task.failed"
)

// Standard error codes shared across Go Bridge, Extension, and MCP tools.
const (
	ErrExtensionDisconnected = "EXTENSION_DISCONNECTED"
	ErrNoGeminiTab           = "NO_GEMINI_TAB"
	ErrNotLoggedIn           = "NOT_LOGGED_IN"
	ErrCaptchaRequired       = "CAPTCHA_REQUIRED"
	ErrTabBusy               = "TAB_BUSY"
	ErrModelNotFound         = "MODEL_NOT_FOUND"
	ErrTaskNotFound          = "TASK_NOT_FOUND"
	ErrSelectorNotFound      = "SELECTOR_NOT_FOUND"
	ErrGenerationTimeout     = "GENERATION_TIMEOUT"

	// Auxiliary protocol/internal error codes.
	ErrUnauthorized   = "UNAUTHORIZED"
	ErrInvalidRequest = "INVALID_REQUEST"
	ErrAborted        = "ABORTED"
	ErrInternal       = "INTERNAL_ERROR"
)

// AllStandardErrorCodes lists the 9 standardized bridge error codes.
var AllStandardErrorCodes = []string{
	ErrExtensionDisconnected,
	ErrNoGeminiTab,
	ErrNotLoggedIn,
	ErrCaptchaRequired,
	ErrTabBusy,
	ErrModelNotFound,
	ErrTaskNotFound,
	ErrSelectorNotFound,
	ErrGenerationTimeout,
}

// LockState represents the Tab Lock FSM state.
type LockState string

const (
	LockIdle     LockState = "IDLE"
	LockBusy     LockState = "BUSY"
	LockAborting LockState = "ABORTING"
)

// TaskStatus represents the lifecycle state of an async Task in TaskStore.
type TaskStatus string

const (
	TaskRunning              TaskStatus = "running"
	TaskAwaitingConfirmation TaskStatus = "awaiting_confirmation"
	TaskCompleted            TaskStatus = "completed"
	TaskFailed               TaskStatus = "failed"
	TaskAborted              TaskStatus = "aborted"
)

// ErrorBody carries structured error code and message across WS and MCP.
type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Error implements the error interface so ErrorBody can be returned directly as an error.
func (e *ErrorBody) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// NewError constructs an ErrorBody with the given code and message.
func NewError(code, message string) *ErrorBody {
	return &ErrorBody{Code: code, Message: message}
}

// Envelope is the unified JSON message wrapper sent over WebSocket.
type Envelope struct {
	ID      string          `json:"id,omitempty"`
	Type    MessageType     `json:"type"`
	Action  string          `json:"action,omitempty"`
	Payload json.RawMessage `json:"payload,omitempty"`
	Error   *ErrorBody      `json:"error,omitempty"`
}

// NewEnvelope marshals payload (if non-nil) into an Envelope.
func NewEnvelope(id string, typ MessageType, action string, payload any, errBody *ErrorBody) (Envelope, error) {
	var raw json.RawMessage
	if payload != nil {
		b, err := json.Marshal(payload)
		if err != nil {
			return Envelope{}, fmt.Errorf("marshal envelope payload: %w", err)
		}
		raw = b
	}
	return Envelope{
		ID:      id,
		Type:    typ,
		Action:  action,
		Payload: raw,
		Error:   errBody,
	}, nil
}

// DecodePayload unmarshals the envelope payload into dst.
func (e Envelope) DecodePayload(dst any) error {
	if len(e.Payload) == 0 || string(e.Payload) == "null" {
		return nil
	}
	return json.Unmarshal(e.Payload, dst)
}

// AuthVerifyPayload is sent by the Extension in the first WS frame.
type AuthVerifyPayload struct {
	Token string `json:"token"`
}

// AuthVerifyResponse is returned by the Go Hub on successful auth.
type AuthVerifyResponse struct {
	OK     bool   `json:"ok"`
	ConnID uint64 `json:"conn_id"`
}

// PendingResult represents a cached completion/failure result stored in chrome.storage.session across SW restarts.
type PendingResult struct {
	RequestID       string     `json:"request_id,omitempty"`
	TaskID          string     `json:"task_id,omitempty"`
	Status          TaskStatus `json:"status,omitempty"`
	Reply           string     `json:"reply,omitempty"`
	ConversationURL string     `json:"conversation_url,omitempty"`
	ProgressHint    string     `json:"progress_hint,omitempty"`
	DurationMS      int64      `json:"duration_ms,omitempty"`
	Error           *ErrorBody `json:"error,omitempty"`
}

// StateSyncPayload is emitted by the Extension immediately after auth.verify succeeds.
type StateSyncPayload struct {
	TargetTabID      int            `json:"target_tab_id,omitempty"`
	ExtensionVersion string         `json:"extension_version,omitempty"`
	Generating       bool           `json:"generating"`
	RequestID        string         `json:"request_id,omitempty"`
	TaskID           string         `json:"task_id,omitempty"`
	PendingResult    *PendingResult `json:"pending_result,omitempty"`
}

// StatusGetPayload is sent by Go Hub to query Extension & Gemini tab status.
type StatusGetPayload struct {
	TabID int `json:"tab_id,omitempty"`
}

// StatusGetResponse is returned by the Extension for status.get.
type StatusGetResponse struct {
	ExtensionVersion string `json:"extension_version,omitempty"`
	TargetTabID      int    `json:"target_tab_id,omitempty"`
	LoggedIn         bool   `json:"logged_in"`
	Generating       bool   `json:"generating"`
	CurrentURL       string `json:"current_url,omitempty"`
}

// ChatSendPayload is sent by Go Hub to start a prompt generation in Gemini.
type ChatSendPayload struct {
	TabID         int    `json:"tab_id,omitempty"`
	TaskID        string `json:"task_id,omitempty"`
	Prompt        string `json:"prompt"`
	NewChat       bool   `json:"new_chat,omitempty"`
	Model         string `json:"model,omitempty"`
	Mode          string `json:"mode,omitempty"`
	ThinkingLevel string `json:"thinking_level,omitempty"`
	Tool          string `json:"tool,omitempty"`
	AutoConfirm   *bool  `json:"auto_confirm,omitempty"`
	TimeoutMS     int64  `json:"timeout_ms,omitempty"`
}

// ChatSendAck is the immediate ACK response returned by the Extension upon dispatching chat.send.
type ChatSendAck struct {
	Accepted bool `json:"accepted"`
	TabID    int  `json:"tab_id,omitempty"`
}

// ChatAbortPayload is sent by Go Hub to stop an inflight generation.
type ChatAbortPayload struct {
	TabID     int    `json:"tab_id,omitempty"`
	RequestID string `json:"request_id,omitempty"`
}

// ChatAbortResponse is returned by the Extension after attempting to stop generation.
type ChatAbortResponse struct {
	Aborted bool `json:"aborted"`
	Idle    bool `json:"idle"`
	TabID   int  `json:"tab_id,omitempty"`
}

// ChatReadPayload is sent by Go Hub to read the current conversation from Gemini.
type ChatReadPayload struct {
	TabID      int  `json:"tab_id,omitempty"`
	LatestOnly bool `json:"latest_only"`
}

// ConversationMessage represents a single turn in Gemini conversation history.
type ConversationMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// ChatReadResponse is returned by the Extension for chat.read.
type ChatReadResponse struct {
	TabID           int                   `json:"tab_id,omitempty"`
	ConversationURL string                `json:"conversation_url,omitempty"`
	Messages        []ConversationMessage `json:"messages"`
}

// TaskProgressPayload is emitted by the Extension during generation.
type TaskProgressPayload struct {
	RequestID    string     `json:"request_id,omitempty"`
	TaskID       string     `json:"task_id,omitempty"`
	TabID        int        `json:"tab_id,omitempty"`
	Status       TaskStatus `json:"status,omitempty"`
	Stage        string     `json:"stage,omitempty"`
	ProgressHint string     `json:"progress_hint,omitempty"`
	Reply        string     `json:"reply,omitempty"`
	Progress     float64    `json:"progress,omitempty"`
	Total        float64    `json:"total,omitempty"`
}

// TaskCompletedPayload is emitted by the Extension when generation finishes cleanly.
type TaskCompletedPayload struct {
	RequestID       string `json:"request_id,omitempty"`
	TaskID          string `json:"task_id,omitempty"`
	TabID           int    `json:"tab_id,omitempty"`
	Reply           string `json:"reply"`
	ConversationURL string `json:"conversation_url,omitempty"`
	DurationMS      int64  `json:"duration_ms,omitempty"`
}

// TaskFailedPayload is emitted by the Extension when generation fails.
type TaskFailedPayload struct {
	RequestID string     `json:"request_id,omitempty"`
	TaskID    string     `json:"task_id,omitempty"`
	TabID     int        `json:"tab_id,omitempty"`
	Error     *ErrorBody `json:"error,omitempty"`
}
