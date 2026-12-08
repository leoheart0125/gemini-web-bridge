package hub

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/kenneth/gemini-web-bridge/internal/config"
	"github.com/kenneth/gemini-web-bridge/internal/protocol"
)

func wsURL(srv *httptest.Server) string {
	return "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
}

func dialWithOrigin(ctx context.Context, urlStr, origin string) (*websocket.Conn, *http.Response, error) {
	var hdr http.Header
	if origin != "" {
		hdr = http.Header{"Origin": []string{origin}}
	}
	return websocket.Dial(ctx, urlStr, &websocket.DialOptions{HTTPHeader: hdr})
}

func authAndSync(t *testing.T, ctx context.Context, conn *websocket.Conn, token string, syncPayload protocol.StateSyncPayload) uint64 {
	t.Helper()
	authEnv, err := protocol.NewEnvelope("auth-1", protocol.TypeAuth, protocol.ActionAuthVerify, protocol.AuthVerifyPayload{Token: token}, nil)
	if err != nil {
		t.Fatalf("NewEnvelope auth: %v", err)
	}
	b, _ := json.Marshal(authEnv)
	if err := conn.Write(ctx, websocket.MessageText, b); err != nil {
		t.Fatalf("write auth frame: %v", err)
	}

	_, respBytes, err := conn.Read(ctx)
	if err != nil {
		t.Fatalf("read auth response: %v", err)
	}
	var resp protocol.Envelope
	if err := json.Unmarshal(respBytes, &resp); err != nil {
		t.Fatalf("unmarshal auth response: %v", err)
	}
	if resp.Error != nil {
		t.Fatalf("unexpected auth error: %+v", resp.Error)
	}
	var ar protocol.AuthVerifyResponse
	if err := resp.DecodePayload(&ar); err != nil || !ar.OK {
		t.Fatalf("expected ok auth response, got %+v err=%v", ar, err)
	}

	syncEnv, _ := protocol.NewEnvelope("sync-1", protocol.TypeEvent, protocol.ActionStateSync, syncPayload, nil)
	sb, _ := json.Marshal(syncEnv)
	if err := conn.Write(ctx, websocket.MessageText, sb); err != nil {
		t.Fatalf("write state.sync: %v", err)
	}
	return ar.ConnID
}

func TestOriginPatternsMatchesChromeExtensionScheme(t *testing.T) {
	const allowedExt = "chrome-extension://" + config.DefaultExtensionID
	h := New(Options{
		Token:          "secret-token",
		OriginPatterns: []string{allowedExt},
	})
	defer h.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. Exact allowed chrome-extension://<id> Origin must succeed.
	conn, resp, err := dialWithOrigin(ctx, wsURL(srv), allowedExt)
	if err != nil {
		t.Fatalf("expected allowed chrome-extension origin to connect, got err=%v resp=%v", err, resp)
	}
	_ = conn.Close(websocket.StatusNormalClosure, "done")

	// 2. Different extension ID must be rejected.
	if badConn, badResp, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"); err == nil {
		_ = badConn.CloseNow()
		t.Fatal("expected wrong extension ID origin to be rejected")
	} else if badResp != nil && badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for wrong extension ID, got %d", badResp.StatusCode)
	}

	// 3. Same ID with http:// scheme instead of chrome-extension:// must be rejected.
	if badConn, badResp, err := dialWithOrigin(ctx, wsURL(srv), "http://"+config.DefaultExtensionID); err == nil {
		_ = badConn.CloseNow()
		t.Fatal("expected http:// scheme with extension host to be rejected")
	} else if badResp != nil && badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for wrong scheme, got %d", badResp.StatusCode)
	}

	// 4. Arbitrary web origin must be rejected.
	if badConn, badResp, err := dialWithOrigin(ctx, wsURL(srv), "https://evil.example.com"); err == nil {
		_ = badConn.CloseNow()
		t.Fatal("expected https://evil.example.com origin to be rejected")
	} else if badResp != nil && badResp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden for web origin, got %d", badResp.StatusCode)
	}
}

func TestFirstFrameAuthTimeoutAndWrongToken(t *testing.T) {
	h := New(Options{
		Token:          "valid-secret",
		OriginPatterns: []string{"chrome-extension://" + config.DefaultExtensionID},
		AuthTimeout:    80 * time.Millisecond,
	})
	defer h.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	// Case 1: Silence triggers 3s (80ms in test) auth timeout.
	c1, _, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://"+config.DefaultExtensionID)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	if _, _, err := c1.Read(ctx); err == nil {
		t.Fatal("expected connection to close on auth timeout")
	}
	_ = c1.CloseNow()

	// Case 2: Wrong token returns UNAUTHORIZED and closes.
	c2, _, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://"+config.DefaultExtensionID)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	badAuth, _ := protocol.NewEnvelope("a1", protocol.TypeAuth, protocol.ActionAuthVerify, protocol.AuthVerifyPayload{Token: "wrong"}, nil)
	b, _ := json.Marshal(badAuth)
	_ = c2.Write(ctx, websocket.MessageText, b)
	_, respBytes, err := c2.Read(ctx)
	if err == nil {
		var env protocol.Envelope
		if jErr := json.Unmarshal(respBytes, &env); jErr != nil || env.Error == nil || env.Error.Code != protocol.ErrUnauthorized {
			t.Fatalf("expected UNAUTHORIZED envelope, got %s", string(respBytes))
		}
		if _, _, err := c2.Read(ctx); err == nil {
			t.Fatal("expected close after UNAUTHORIZED")
		}
	}
	_ = c2.CloseNow()

	if connected, _, _, _ := h.Snapshot(); connected {
		t.Fatal("expected hub not to be connected after failed auth")
	}
}

func TestMonotonicConnIDPreventsStaleCleanupRace(t *testing.T) {
	h := New(Options{
		Token:          "secret",
		OriginPatterns: []string{"chrome-extension://" + config.DefaultExtensionID},
	})
	defer h.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c1, _, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://"+config.DefaultExtensionID)
	if err != nil {
		t.Fatalf("dial c1: %v", err)
	}
	id1 := authAndSync(t, ctx, c1, "secret", protocol.StateSyncPayload{TargetTabID: 11})

	c2, _, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://"+config.DefaultExtensionID)
	if err != nil {
		t.Fatalf("dial c2: %v", err)
	}
	defer c2.CloseNow()
	id2 := authAndSync(t, ctx, c2, "secret", protocol.StateSyncPayload{TargetTabID: 22})

	if id2 <= id1 {
		t.Fatalf("expected strictly increasing conn_id, got id1=%d id2=%d", id1, id2)
	}

	// Ensure c1 finishes closing and triggers cleanupConn.
	_ = c1.Close(websocket.StatusNormalClosure, "bye")
	time.Sleep(50 * time.Millisecond)

	connected, _, tabID, _ := h.Snapshot()
	if !connected {
		t.Fatal("expected hub to remain connected for conn_id 2 after conn_id 1 closed")
	}
	if tabID != 22 {
		t.Fatalf("expected targetTabID=22, got %d", tabID)
	}
}

func TestPingPongResetsReadDeadline(t *testing.T) {
	h := New(Options{
		Token:          "secret",
		OriginPatterns: []string{"chrome-extension://" + config.DefaultExtensionID},
		ReadDeadline:   120 * time.Millisecond,
	})
	defer h.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, _, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://"+config.DefaultExtensionID)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.CloseNow()
	authAndSync(t, ctx, c, "secret", protocol.StateSyncPayload{TargetTabID: 1})

	// Send 4 pings spaced 50ms apart (total 200ms > 120ms ReadDeadline).
	for i := 0; i < 4; i++ {
		time.Sleep(50 * time.Millisecond)
		ping, _ := protocol.NewEnvelope("p1", protocol.TypePing, "", nil, nil)
		pb, _ := json.Marshal(ping)
		if err := c.Write(ctx, websocket.MessageText, pb); err != nil {
			t.Fatalf("write ping #%d failed: %v", i, err)
		}
		_, respBytes, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read pong #%d failed: %v", i, err)
		}
		var pong protocol.Envelope
		if err := json.Unmarshal(respBytes, &pong); err != nil || pong.Type != protocol.TypePong {
			t.Fatalf("expected pong, got %s", string(respBytes))
		}
	}

	// Now stop sending frames and verify ReadDeadline closes the dead peer.
	if _, _, err := c.Read(ctx); err == nil {
		t.Fatal("expected ReadDeadline to close idle connection")
	}
}

func TestChatFlowTabLockAndReadOnlyBypass(t *testing.T) {
	h := New(Options{
		Token:          "secret",
		OriginPatterns: []string{"chrome-extension://" + config.DefaultExtensionID},
	})
	defer h.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, _, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://"+config.DefaultExtensionID)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.CloseNow()
	authAndSync(t, ctx, c, "secret", protocol.StateSyncPayload{TargetTabID: 77, ExtensionVersion: "1.0.0"})

	// Mock extension loop handling chat.send, status.get, chat.read.
	go func() {
		for {
			_, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			var env protocol.Envelope
			if json.Unmarshal(data, &env) != nil || env.Type != protocol.TypeRequest {
				continue
			}
			switch env.Action {
			case protocol.ActionStatusGet:
				resp, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.StatusGetResponse{
					ExtensionVersion: "1.0.0",
					TargetTabID:      77,
					LoggedIn:         true,
					Generating:       true,
					CurrentURL:       "https://gemini.google.com/app",
				}, nil)
				b, _ := json.Marshal(resp)
				_ = c.Write(ctx, websocket.MessageText, b)
			case protocol.ActionChatRead:
				resp, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.ChatReadResponse{
					TabID:           77,
					ConversationURL: "https://gemini.google.com/app/1",
					Messages:        []protocol.ConversationMessage{{Role: "model", Content: "partial"}},
				}, nil)
				b, _ := json.Marshal(resp)
				_ = c.Write(ctx, websocket.MessageText, b)
			case protocol.ActionChatSend:
				ack, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.ChatSendAck{Accepted: true, TabID: 77}, nil)
				b, _ := json.Marshal(ack)
				_ = c.Write(ctx, websocket.MessageText, b)

				reqID := env.ID
				go func() {
					// Emit progress, wait briefly so concurrent calls observe BUSY, then complete.
					prog, _ := protocol.NewEnvelope(reqID, protocol.TypeEvent, protocol.ActionTaskProgress, protocol.TaskProgressPayload{
						RequestID: reqID, Stage: "generating", ProgressHint: "Writing...", Progress: 1, Total: 2,
					}, nil)
					pb, _ := json.Marshal(prog)
					_ = c.Write(ctx, websocket.MessageText, pb)

					time.Sleep(120 * time.Millisecond)

					done, _ := protocol.NewEnvelope(reqID, protocol.TypeEvent, protocol.ActionTaskCompleted, protocol.TaskCompletedPayload{
						RequestID: reqID, TabID: 77, Reply: "**Hello**", ConversationURL: "https://gemini.google.com/app/1", DurationMS: 120,
					}, nil)
					db, _ := json.Marshal(done)
					_ = c.Write(ctx, websocket.MessageText, db)
				}()
			}
		}
	}()

	var progressCount atomic.Int32
	chatErrCh := make(chan error, 1)
	chatResCh := make(chan *ChatResult, 1)
	go func() {
		res, err := h.Chat(ctx, protocol.ChatSendPayload{Prompt: "Hi"}, 5*time.Second, func(p protocol.TaskProgressPayload) {
			progressCount.Add(1)
		})
		chatResCh <- res
		chatErrCh <- err
	}()

	// Wait until lock transitions to BUSY.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		_, state, _, _ := h.Snapshot()
		if state == protocol.LockBusy {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// Second write call must fail immediately with TAB_BUSY.
	_, err = h.Chat(ctx, protocol.ChatSendPayload{Prompt: "concurrent"}, 2*time.Second, nil)
	var eb *protocol.ErrorBody
	if !errors.As(err, &eb) || eb.Code != protocol.ErrTabBusy {
		t.Fatalf("expected TAB_BUSY while BUSY, got %v", err)
	}

	// Read-only Status and ReadConversation must NOT be blocked while BUSY.
	st, err := h.Status(ctx, 0)
	if err != nil || !st.Connected || !st.Busy || st.LockState != protocol.LockBusy {
		t.Fatalf("expected non-blocked busy status, got st=%+v err=%v", st, err)
	}
	cr, err := h.ReadConversation(ctx, 0, true)
	if err != nil || len(cr.Messages) != 1 || cr.Messages[0].Content != "partial" {
		t.Fatalf("expected non-blocked chat.read, got cr=%+v err=%v", cr, err)
	}

	if err := <-chatErrCh; err != nil {
		t.Fatalf("primary Chat failed: %v", err)
	}
	res := <-chatResCh
	if res.Reply != "**Hello**" || progressCount.Load() == 0 {
		t.Fatalf("unexpected chat result=%+v progressCount=%d", res, progressCount.Load())
	}

	_, state, _, _ := h.Snapshot()
	if state != protocol.LockIdle {
		t.Fatalf("expected lock back to IDLE, got %s", state)
	}
}

func TestCancelAndTimeoutTriggersAbortAndDropsLateEvents(t *testing.T) {
	h := New(Options{
		Token:             "secret",
		OriginPatterns:    []string{"chrome-extension://" + config.DefaultExtensionID},
		AbortGraceTimeout: 500 * time.Millisecond,
	})
	defer h.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, _, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://"+config.DefaultExtensionID)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer c.CloseNow()
	authAndSync(t, ctx, c, "secret", protocol.StateSyncPayload{TargetTabID: 55})

	abortSeen := make(chan string, 1)
	go func() {
		for {
			_, data, err := c.Read(ctx)
			if err != nil {
				return
			}
			var env protocol.Envelope
			if json.Unmarshal(data, &env) != nil || env.Type != protocol.TypeRequest {
				continue
			}
			switch env.Action {
			case protocol.ActionChatSend:
				ack, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.ChatSendAck{Accepted: true, TabID: 55}, nil)
				b, _ := json.Marshal(ack)
				_ = c.Write(ctx, websocket.MessageText, b)
			case protocol.ActionChatAbort:
				var ap protocol.ChatAbortPayload
				_ = env.DecodePayload(&ap)
				abortSeen <- ap.RequestID

				// Simulate a late task.completed arriving before abort completes; it must be dropped.
				late, _ := protocol.NewEnvelope(ap.RequestID, protocol.TypeEvent, protocol.ActionTaskCompleted, protocol.TaskCompletedPayload{
					RequestID: ap.RequestID, Reply: "late",
				}, nil)
				lb, _ := json.Marshal(late)
				_ = c.Write(ctx, websocket.MessageText, lb)

				time.Sleep(40 * time.Millisecond)
				resp, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.ChatAbortResponse{Aborted: true, Idle: true, TabID: 55}, nil)
				rb, _ := json.Marshal(resp)
				_ = c.Write(ctx, websocket.MessageText, rb)
			}
		}
	}()

	_, err = h.Chat(ctx, protocol.ChatSendPayload{Prompt: "slow"}, 60*time.Millisecond, nil)
	var eb *protocol.ErrorBody
	if !errors.As(err, &eb) || eb.Code != protocol.ErrGenerationTimeout {
		t.Fatalf("expected GENERATION_TIMEOUT, got %v", err)
	}

	select {
	case reqID := <-abortSeen:
		if reqID == "" {
			t.Fatal("expected non-empty aborted request_id")
		}
	case <-time.After(time.Second):
		t.Fatal("expected chat.abort to be dispatched on timeout")
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		_, state, _, _ := h.Snapshot()
		if state == protocol.LockIdle {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	_, state, _, _ := h.Snapshot()
	t.Fatalf("expected lock to return to IDLE after chat.abort response, got %s", state)
}

func TestStateSyncReconcilesPendingResultAfterReconnect(t *testing.T) {
	h := New(Options{
		Token:                  "secret",
		OriginPatterns:         []string{"chrome-extension://" + config.DefaultExtensionID},
		DisconnectGraceTimeout: 2 * time.Second,
	})
	defer h.Close()

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", h.ServeWS)
	srv := httptest.NewServer(mux)
	defer srv.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c1, _, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://"+config.DefaultExtensionID)
	if err != nil {
		t.Fatalf("dial c1: %v", err)
	}
	authAndSync(t, ctx, c1, "secret", protocol.StateSyncPayload{TargetTabID: 99})

	var capturedReqID string
	go func() {
		_, data, err := c1.Read(ctx)
		if err != nil {
			return
		}
		var env protocol.Envelope
		_ = json.Unmarshal(data, &env)
		capturedReqID = env.ID
		ack, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, env.Action, protocol.ChatSendAck{Accepted: true, TabID: 99}, nil)
		b, _ := json.Marshal(ack)
		_ = c1.Write(ctx, websocket.MessageText, b)
	}()

	startRes, err := h.StartTask(ctx, protocol.ChatSendPayload{Prompt: "deep research", Mode: "deep_research"})
	if err != nil {
		t.Fatalf("StartTask failed: %v", err)
	}

	// Simulate extension disconnect mid-task.
	_ = c1.Close(websocket.StatusNormalClosure, "sw restart")
	time.Sleep(30 * time.Millisecond)

	// Reconnect and deliver pending_result via state.sync.
	c2, _, err := dialWithOrigin(ctx, wsURL(srv), "chrome-extension://"+config.DefaultExtensionID)
	if err != nil {
		t.Fatalf("dial c2: %v", err)
	}
	defer c2.CloseNow()

	authAndSync(t, ctx, c2, "secret", protocol.StateSyncPayload{
		TargetTabID: 99,
		Generating:  false,
		PendingResult: &protocol.PendingResult{
			RequestID:       capturedReqID,
			TaskID:          startRes.TaskID,
			Status:          protocol.TaskCompleted,
			Reply:           "# Research Done",
			ConversationURL: "https://gemini.google.com/app/dr1",
			DurationMS:      5500,
		},
	})

	time.Sleep(40 * time.Millisecond)

	rec, err := h.GetTask(startRes.TaskID)
	if err != nil {
		t.Fatalf("GetTask failed: %v", err)
	}
	if rec.Status != protocol.TaskCompleted || rec.Reply != "# Research Done" {
		t.Fatalf("expected reconciled completed task, got %+v", rec)
	}
	_, lockState, _, _ := h.Snapshot()
	if lockState != protocol.LockIdle {
		t.Fatalf("expected lock reconciled to IDLE, got %s", lockState)
	}
}
