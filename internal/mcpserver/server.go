package mcpserver

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/kenneth/gemini-web-bridge/internal/hub"
	"github.com/kenneth/gemini-web-bridge/internal/protocol"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	ServerName    = "gemini-web-bridge"
	ServerVersion = "0.2.0"

	DefaultStreamKeepAlive = 15 * time.Second
	DefaultSessionTimeout  = 30 * time.Minute
	DefaultChatTimeoutSec  = 120
)

// StatusInput is the input schema for gemini_status.
type StatusInput struct {
	TabID int `json:"tab_id,omitempty" jsonschema:"Optional target Gemini tab ID (reserved for Phase 3 per-tab lock)"`
}

// ChatInput is the input schema for gemini_chat.
type ChatInput struct {
	Prompt        string `json:"prompt" jsonschema:"Prompt text to send to Gemini web UI (supports multiline and code blocks)"`
	NewChat       bool   `json:"new_chat,omitempty" jsonschema:"Start a new conversation before sending the prompt"`
	Model         string `json:"model,omitempty" jsonschema:"Optional model keyword (e.g. Auto, Hydrogen, Neon, Carbon, Flash, Pro)"`
	Mode          string `json:"mode,omitempty" jsonschema:"Optional top-level Gemini UI mode: chat (default) or task"`
	ThinkingLevel string `json:"thinking_level,omitempty" jsonschema:"Optional thinking effort level in Chat mode: low, medium, or high"`
	Tool          string `json:"tool,omitempty" jsonschema:"Optional Gemini + tool to enable in Chat mode: deep_research, canvas, google_search, guided_learning, create_image, create_video, create_music"`
	TimeoutSec    int    `json:"timeout_sec,omitempty" jsonschema:"Maximum wait time in seconds (default 120, suggested 10-300)"`
	TabID         int    `json:"tab_id,omitempty" jsonschema:"Optional target Gemini tab ID (reserved)"`
}

// StartTaskInput is the input schema for gemini_start_task.
type StartTaskInput struct {
	Prompt        string `json:"prompt" jsonschema:"Prompt text for the long-running task"`
	Mode          string `json:"mode,omitempty" jsonschema:"Optional Gemini mode: deep_research, task, thinking, chat, or default"`
	Model         string `json:"model,omitempty" jsonschema:"Optional model keyword (e.g. Auto, Hydrogen, Neon, Carbon)"`
	ThinkingLevel string `json:"thinking_level,omitempty" jsonschema:"Optional thinking effort level in Chat mode: low, medium, or high"`
	Tool          string `json:"tool,omitempty" jsonschema:"Optional Gemini + tool to enable in Chat mode (e.g. deep_research, canvas, guided_learning)"`
	NewChat       *bool  `json:"new_chat,omitempty" jsonschema:"Start a new conversation before sending (default true)"`
	AutoConfirm   *bool  `json:"auto_confirm,omitempty" jsonschema:"Automatically click Start research if Deep Research presents a plan (default true)"`
	TabID         int    `json:"tab_id,omitempty" jsonschema:"Optional target Gemini tab ID (reserved)"`
}

// GetTaskInput is the input schema for gemini_get_task.
type GetTaskInput struct {
	TaskID string `json:"task_id" jsonschema:"Task UUID returned by gemini_start_task"`
}

// GetTaskOutput is the output schema for gemini_get_task.
type GetTaskOutput struct {
	TaskID          string              `json:"task_id"`
	Status          protocol.TaskStatus `json:"status"`
	ProgressHint    string              `json:"progress_hint,omitempty"`
	Reply           string              `json:"reply,omitempty"`
	ConversationURL string              `json:"conversation_url,omitempty"`
	Error           *protocol.ErrorBody `json:"error,omitempty"`
}

// ReadConversationInput is the input schema for gemini_read_conversation.
type ReadConversationInput struct {
	LatestOnly *bool `json:"latest_only,omitempty" jsonschema:"Read only the latest model reply (default true) or all visible turns"`
	TabID      int   `json:"tab_id,omitempty" jsonschema:"Optional target Gemini tab ID (reserved)"`
}

// NewServer creates an *mcp.Server with all 5 gemini_* tools registered against h.
func NewServer(h *hub.Hub, logger *slog.Logger) *mcp.Server {
	if logger == nil {
		logger = slog.Default()
	}

	srv := mcp.NewServer(&mcp.Implementation{
		Name:    ServerName,
		Version: ServerVersion,
	}, &mcp.ServerOptions{
		Logger: logger,
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "gemini_status",
		Description: "Check Chrome Extension WebSocket connectivity, Gemini tab availability, login status, and Tab Lock state.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in StatusInput) (*mcp.CallToolResult, hub.StatusResult, error) {
		res, err := h.Status(ctx, in.TabID)
		return nil, res, err
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "gemini_chat",
		Description: "Send a prompt synchronously to the web Gemini UI, streaming progress notifications and returning the Markdown reply.",
	}, func(ctx context.Context, req *mcp.CallToolRequest, in ChatInput) (*mcp.CallToolResult, hub.ChatResult, error) {
		if strings.TrimSpace(in.Prompt) == "" {
			return nil, hub.ChatResult{}, protocol.NewError(protocol.ErrInvalidRequest, "prompt must not be empty")
		}
		timeoutSec := in.TimeoutSec
		if timeoutSec <= 0 {
			timeoutSec = DefaultChatTimeoutSec
		}

		var progressSeq atomic.Uint64
		var progressToken any
		var session *mcp.ServerSession
		if req != nil && req.Params != nil {
			progressToken = req.Params.GetProgressToken()
			session = req.Session
		}

		onProgress := func(p protocol.TaskProgressPayload) {
			if progressToken == nil || session == nil {
				return
			}
			val := p.Progress
			if val <= 0 {
				val = float64(progressSeq.Add(1))
			}
			msg := p.ProgressHint
			if msg == "" {
				msg = p.Stage
			}
			_ = session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{
				ProgressToken: progressToken,
				Progress:      val,
				Total:         p.Total,
				Message:       msg,
			})
		}

		res, err := h.Chat(ctx, protocol.ChatSendPayload{
			TabID:         in.TabID,
			Prompt:        in.Prompt,
			NewChat:       in.NewChat,
			Model:         in.Model,
			Mode:          in.Mode,
			ThinkingLevel: in.ThinkingLevel,
			Tool:          in.Tool,
		}, time.Duration(timeoutSec)*time.Second, onProgress)
		if err != nil {
			return nil, hub.ChatResult{}, err
		}
		return nil, *res, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "gemini_start_task",
		Description: "Start an asynchronous long-running task (e.g. Deep Research or Extended Thinking) and return a task_id immediately.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in StartTaskInput) (*mcp.CallToolResult, hub.StartTaskResult, error) {
		if strings.TrimSpace(in.Prompt) == "" {
			return nil, hub.StartTaskResult{}, protocol.NewError(protocol.ErrInvalidRequest, "prompt must not be empty")
		}
		newChat := true
		if in.NewChat != nil {
			newChat = *in.NewChat
		}
		autoConfirm := true
		if in.AutoConfirm != nil {
			autoConfirm = *in.AutoConfirm
		}

		res, err := h.StartTask(ctx, protocol.ChatSendPayload{
			TabID:         in.TabID,
			Prompt:        in.Prompt,
			Model:         in.Model,
			Mode:          in.Mode,
			ThinkingLevel: in.ThinkingLevel,
			Tool:          in.Tool,
			NewChat:       newChat,
			AutoConfirm:   &autoConfirm,
		})
		if err != nil {
			return nil, hub.StartTaskResult{}, err
		}
		return nil, *res, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "gemini_get_task",
		Description: "Poll the current status, progress hint, or final Markdown reply of an asynchronous task by task_id.",
	}, func(_ context.Context, _ *mcp.CallToolRequest, in GetTaskInput) (*mcp.CallToolResult, GetTaskOutput, error) {
		if strings.TrimSpace(in.TaskID) == "" {
			return nil, GetTaskOutput{}, protocol.NewError(protocol.ErrInvalidRequest, "task_id must not be empty")
		}
		rec, err := h.GetTask(in.TaskID)
		if err != nil {
			return nil, GetTaskOutput{}, err
		}
		return nil, GetTaskOutput{
			TaskID:          rec.TaskID,
			Status:          rec.Status,
			ProgressHint:    rec.ProgressHint,
			Reply:           rec.Reply,
			ConversationURL: rec.ConversationURL,
			Error:           rec.Error,
		}, nil
	})

	mcp.AddTool(srv, &mcp.Tool{
		Name:        "gemini_read_conversation",
		Description: "Read the latest reply or full visible conversation from the bound Gemini tab without modifying Tab Lock.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in ReadConversationInput) (*mcp.CallToolResult, protocol.ChatReadResponse, error) {
		latestOnly := true
		if in.LatestOnly != nil {
			latestOnly = *in.LatestOnly
		}
		res, err := h.ReadConversation(ctx, in.TabID, latestOnly)
		if err != nil {
			return nil, protocol.ChatReadResponse{}, err
		}
		return nil, res, nil
	})

	return srv
}

// NewHTTPHandler mounts the MCP Streamable HTTP handler wrapped in outer http.NewCrossOriginProtection().
func NewHTTPHandler(h *hub.Hub, logger *slog.Logger) http.Handler {
	srv := NewServer(h, logger)
	streamable := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return srv
	}, &mcp.StreamableHTTPOptions{
		Logger:                     logger,
		StreamKeepAlive:            DefaultStreamKeepAlive,
		SessionTimeout:             DefaultSessionTimeout,
		DisableLocalhostProtection: false,
	})
	return http.NewCrossOriginProtection().Handler(streamable)
}
