package mcpserver

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/kenneth/gemini-web-bridge/internal/config"
	"github.com/kenneth/gemini-web-bridge/internal/hub"
	"github.com/kenneth/gemini-web-bridge/internal/protocol"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func connectMockExtension(t *testing.T, ctx context.Context, wsEndpoint, token string, handler func(env protocol.Envelope, send func(protocol.Envelope))) *websocket.Conn {
	t.Helper()
	conn, _, err := websocket.Dial(ctx, wsEndpoint, &websocket.DialOptions{
		HTTPHeader: http.Header{"Origin": []string{"chrome-extension://" + config.DefaultExtensionID}},
	})
	if err != nil {
		t.Fatalf("ws dial failed: %v", err)
	}

	authEnv, _ := protocol.NewEnvelope("auth-1", protocol.TypeAuth, protocol.ActionAuthVerify, protocol.AuthVerifyPayload{Token: token}, nil)
	b, _ := json.Marshal(authEnv)
	if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatalf("write auth failed: %v", err)
	}
	if _, _, err := conn.Read(ctx); err != nil {
		t.Fatalf("read auth resp failed: %v", err)
	}

	syncEnv, _ := protocol.NewEnvelope("sync-1", protocol.TypeEvent, protocol.ActionStateSync, protocol.StateSyncPayload{
		TargetTabID:      101,
		ExtensionVersion: "0.1.0",
		Generating:       false,
	}, nil)
	sb, _ := json.Marshal(syncEnv)
	if err := conn.Write(ctx, websocket.MessageText, sb); err != nil {
		t.Fatalf("write state.sync failed: %v", err)
	}

	var writeMu sync.Mutex
	send := func(env protocol.Envelope) {
		raw, _ := json.Marshal(env)
		writeMu.Lock()
		_ = conn.Write(ctx, websocket.MessageText, raw)
		writeMu.Unlock()
	}

	go func() {
		for {
			_, data, err := conn.Read(ctx)
			if err != nil {
				return
			}
			var env protocol.Envelope
			if json.Unmarshal(data, &env) != nil || env.Type != protocol.TypeRequest {
				continue
			}
			handler(env, send)
		}
	}()
	return conn
}

func TestMCPToolsEndToEndAndProgressNotifications(t *testing.T) {
	h := hub.New(hub.Options{
		Token:          "mcp-test-token",
		OriginPatterns: []string{"chrome-extension://" + config.DefaultExtensionID},
	})
	defer h.Close()

	mux := http.NewServeMux()
	mux.Handle("/mcp", NewHTTPHandler(h, nil))
	mux.HandleFunc("/ws", h.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	wsEndpoint := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	extConn := connectMockExtension(t, ctx, wsEndpoint, "mcp-test-token", func(env protocol.Envelope, send func(protocol.Envelope)) {
		switch env.Action {
		case protocol.ActionStatusGet:
			resp, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.StatusGetResponse{
				ExtensionVersion: "0.1.0",
				TargetTabID:      101,
				LoggedIn:         true,
				Generating:       false,
				CurrentURL:       "https://gemini.google.com/app",
			}, nil)
			send(resp)
		case protocol.ActionChatSend:
			var p protocol.ChatSendPayload
			_ = env.DecodePayload(&p)

			ack, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.ChatSendAck{Accepted: true, TabID: 101}, nil)
			send(ack)

			if p.TaskID != "" {
				// Async task: emit awaiting_confirmation then completed.
				go func() {
					prog, _ := protocol.NewEnvelope(env.ID, protocol.TypeEvent, protocol.ActionTaskProgress, protocol.TaskProgressPayload{
						RequestID:    env.ID,
						TaskID:       p.TaskID,
						Status:       protocol.TaskAwaitingConfirmation,
						ProgressHint: "Plan ready",
						Reply:        "Plan summary",
					}, nil)
					send(prog)
					time.Sleep(30 * time.Millisecond)
					done, _ := protocol.NewEnvelope(env.ID, protocol.TypeEvent, protocol.ActionTaskCompleted, protocol.TaskCompletedPayload{
						RequestID:       env.ID,
						TaskID:          p.TaskID,
						TabID:           101,
						Reply:           "# Async Report",
						ConversationURL: "https://gemini.google.com/app/dr",
						DurationMS:      30,
					}, nil)
					send(done)
				}()
				return
			}

			// Sync chat: emit progress then completed.
			go func() {
				prog, _ := protocol.NewEnvelope(env.ID, protocol.TypeEvent, protocol.ActionTaskProgress, protocol.TaskProgressPayload{
					RequestID:    env.ID,
					Stage:        "generating",
					ProgressHint: "Generating response",
					Progress:     1,
					Total:        2,
				}, nil)
				send(prog)
				time.Sleep(20 * time.Millisecond)
				done, _ := protocol.NewEnvelope(env.ID, protocol.TypeEvent, protocol.ActionTaskCompleted, protocol.TaskCompletedPayload{
					RequestID:       env.ID,
					TabID:           101,
					Reply:           "Hello from **Gemini**",
					ConversationURL: "https://gemini.google.com/app/c1",
					DurationMS:      20,
				}, nil)
				send(done)
			}()
		case protocol.ActionChatRead:
			resp, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.ChatReadResponse{
				TabID:           101,
				ConversationURL: "https://gemini.google.com/app/c1",
				Messages: []protocol.ConversationMessage{
					{Role: "model", Content: "Hello from **Gemini**"},
				},
			}, nil)
			send(resp)
		}
	})
	defer extConn.CloseNow()

	var progressMu sync.Mutex
	var progressMsgs []string

	client := mcp.NewClient(&mcp.Implementation{Name: "test-agy", Version: "1.0.0"}, &mcp.ClientOptions{
		ProgressNotificationHandler: func(_ context.Context, req *mcp.ProgressNotificationClientRequest) {
			progressMu.Lock()
			progressMsgs = append(progressMsgs, req.Params.Message)
			progressMu.Unlock()
		},
	})
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   srv.URL + "/mcp",
		HTTPClient: srv.Client(),
	}, nil)
	if err != nil {
		t.Fatalf("MCP client connect failed: %v", err)
	}
	defer session.Close()

	// Verify all 5 tools are listed.
	toolsRes, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools failed: %v", err)
	}
	if len(toolsRes.Tools) != 5 {
		t.Fatalf("expected 5 tools, got %d", len(toolsRes.Tools))
	}

	// 1. gemini_status
	statusCall, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "gemini_status"})
	if err != nil || statusCall.IsError {
		t.Fatalf("gemini_status failed: err=%v res=%+v", err, statusCall)
	}

	// 2. gemini_chat with progressToken
	chatParams := &mcp.CallToolParams{
		Name:      "gemini_chat",
		Arguments: map[string]any{"prompt": "Say hello", "model": "Pro"},
	}
	chatParams.SetProgressToken("prog-1")
	chatCall, err := session.CallTool(ctx, chatParams)
	if err != nil || chatCall.IsError {
		t.Fatalf("gemini_chat failed: err=%v res=%+v", err, chatCall)
	}
	progressMu.Lock()
	gotProg := len(progressMsgs)
	progressMu.Unlock()
	if gotProg == 0 {
		t.Fatal("expected at least 1 MCP notifications/progress event during gemini_chat")
	}

	// 3. gemini_start_task (defaults auto_confirm=true, new_chat=true) + gemini_get_task
	startCall, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "gemini_start_task",
		Arguments: map[string]any{"prompt": "Research topic", "mode": "deep_research"},
	})
	if err != nil || startCall.IsError {
		t.Fatalf("gemini_start_task failed: err=%v res=%+v", err, startCall)
	}
	rawStart, _ := json.Marshal(startCall.StructuredContent)
	var startOut hub.StartTaskResult
	_ = json.Unmarshal(rawStart, &startOut)
	if startOut.TaskID == "" || startOut.Status != protocol.TaskRunning {
		t.Fatalf("unexpected start_task output: %+v", startOut)
	}

	// Poll gemini_get_task until completed.
	var taskOut GetTaskOutput
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		getCall, err := session.CallTool(ctx, &mcp.CallToolParams{
			Name:      "gemini_get_task",
			Arguments: map[string]any{"task_id": startOut.TaskID},
		})
		if err != nil || getCall.IsError {
			t.Fatalf("gemini_get_task failed: err=%v res=%+v", err, getCall)
		}
		rawGet, _ := json.Marshal(getCall.StructuredContent)
		_ = json.Unmarshal(rawGet, &taskOut)
		if taskOut.Status == protocol.TaskCompleted {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	if taskOut.Status != protocol.TaskCompleted || taskOut.Reply != "# Async Report" {
		t.Fatalf("expected completed task output, got %+v", taskOut)
	}

	// Missing task_id returns TASK_NOT_FOUND tool error.
	missingCall, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "gemini_get_task",
		Arguments: map[string]any{"task_id": "does-not-exist"},
	})
	if err != nil {
		t.Fatalf("unexpected protocol error for missing task: %v", err)
	}
	if !missingCall.IsError {
		t.Fatal("expected IsError=true for missing task")
	}

	// 4. gemini_read_conversation
	readCall, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name:      "gemini_read_conversation",
		Arguments: map[string]any{"latest_only": true},
	})
	if err != nil || readCall.IsError {
		t.Fatalf("gemini_read_conversation failed: err=%v res=%+v", err, readCall)
	}
}

func TestCrossOriginProtectionRejectsBrowserCrossOriginPost(t *testing.T) {
	h := hub.New(hub.Options{Token: "t", OriginPatterns: []string{"chrome-extension://" + config.DefaultExtensionID}})
	defer h.Close()

	mux := http.NewServeMux()
	mux.Handle("/mcp", NewHTTPHandler(h, nil))
	srv := httptest.NewServer(mux)
	defer srv.Close()

	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/mcp", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "https://evil.example.com")
	req.Header.Set("Sec-Fetch-Site", "cross-site")

	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("POST /mcp failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden from CrossOriginProtection, got %d", resp.StatusCode)
	}
}

func TestChatSendForwardsModeModelThinkingLevelAndTool(t *testing.T) {
	h := hub.New(hub.Options{
		Token:          "mcp-forward-token",
		OriginPatterns: []string{"chrome-extension://" + config.DefaultExtensionID},
	})
	defer h.Close()

	mux := http.NewServeMux()
	mux.Handle("/mcp", NewHTTPHandler(h, nil))
	mux.HandleFunc("/ws", h.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	var mu sync.Mutex
	var captured []protocol.ChatSendPayload

	wsEndpoint := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	extConn := connectMockExtension(t, ctx, wsEndpoint, "mcp-forward-token", func(env protocol.Envelope, send func(protocol.Envelope)) {
		if env.Action != protocol.ActionChatSend {
			return
		}
		var p protocol.ChatSendPayload
		_ = env.DecodePayload(&p)
		mu.Lock()
		captured = append(captured, p)
		mu.Unlock()

		ack, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.ChatSendAck{Accepted: true, TabID: 101}, nil)
		send(ack)

		go func() {
			time.Sleep(10 * time.Millisecond)
			done, _ := protocol.NewEnvelope(env.ID, protocol.TypeEvent, protocol.ActionTaskCompleted, protocol.TaskCompletedPayload{
				RequestID:       env.ID,
				TaskID:          p.TaskID,
				TabID:           101,
				Reply:           "ok",
				ConversationURL: "https://gemini.google.com/app/c2",
				DurationMS:      10,
			}, nil)
			send(done)
		}()
	})
	defer extConn.CloseNow()

	client := mcp.NewClient(&mcp.Implementation{Name: "test-agy", Version: "1.0.0"}, nil)
	session, err := client.Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint:   srv.URL + "/mcp",
		HTTPClient: srv.Client(),
	}, nil)
	if err != nil {
		t.Fatalf("MCP client connect failed: %v", err)
	}
	defer session.Close()

	chatCall, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "gemini_chat",
		Arguments: map[string]any{
			"prompt":         "Use canvas",
			"model":          "Neon",
			"mode":           "chat",
			"thinking_level": "high",
			"tool":           "canvas",
		},
	})
	if err != nil || chatCall.IsError {
		t.Fatalf("gemini_chat failed: err=%v res=%+v", err, chatCall)
	}

	startCall, err := session.CallTool(ctx, &mcp.CallToolParams{
		Name: "gemini_start_task",
		Arguments: map[string]any{
			"prompt":         "Research topic",
			"mode":           "chat",
			"model":          "Hydrogen",
			"thinking_level": "medium",
			"tool":           "deep_research",
		},
	})
	if err != nil || startCall.IsError {
		t.Fatalf("gemini_start_task failed: err=%v res=%+v", err, startCall)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(captured) != 2 {
		t.Fatalf("expected 2 captured chat.send payloads, got %d", len(captured))
	}
	if captured[0].Model != "Neon" || captured[0].Mode != "chat" || captured[0].ThinkingLevel != "high" || captured[0].Tool != "canvas" {
		t.Fatalf("gemini_chat payload mismatch: %+v", captured[0])
	}
	if captured[1].Model != "Hydrogen" || captured[1].Mode != "chat" || captured[1].ThinkingLevel != "medium" || captured[1].Tool != "deep_research" {
		t.Fatalf("gemini_start_task payload mismatch: %+v", captured[1])
	}
}
