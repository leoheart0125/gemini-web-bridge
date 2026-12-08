package hub

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/kenneth/gemini-web-bridge/internal/protocol"
)

const (
	DefaultAuthTimeout            = 3 * time.Second
	DefaultReadDeadline           = 45 * time.Second
	DefaultWriteTimeout           = 10 * time.Second
	DefaultAckTimeout             = 10 * time.Second
	DefaultRPCTimeout             = 15 * time.Second
	DefaultAbortGraceTimeout      = 5 * time.Second
	DefaultDisconnectGraceTimeout = 15 * time.Second
	DefaultWSReadLimit            = 16 << 20 // 16 MiB
)

// Options configures a Hub instance.
type Options struct {
	Token                  string
	OriginPatterns         []string
	Logger                 *slog.Logger
	Tasks                  *TaskStore
	AuthTimeout            time.Duration
	ReadDeadline           time.Duration
	WriteTimeout           time.Duration
	AckTimeout             time.Duration
	RPCTimeout             time.Duration
	AbortGraceTimeout      time.Duration
	DisconnectGraceTimeout time.Duration
	MaxReadLimit           int64
}

// StatusResult is the combined status returned to MCP gemini_status and /health callers.
type StatusResult struct {
	Connected        bool               `json:"connected"`
	ExtensionVersion string             `json:"extension_version,omitempty"`
	TargetTabID      int                `json:"target_tab_id,omitempty"`
	LoggedIn         bool               `json:"logged_in"`
	LockState        protocol.LockState `json:"lock_state"`
	Busy             bool               `json:"busy"`
	CurrentURL       string             `json:"current_url,omitempty"`
}

// ChatResult is returned by synchronous Chat calls.
type ChatResult struct {
	Reply           string `json:"reply"`
	ConversationURL string `json:"conversation_url"`
	DurationMS      int64  `json:"duration_ms"`
}

// StartTaskResult is returned by StartTask calls.
type StartTaskResult struct {
	TaskID string              `json:"task_id"`
	Status protocol.TaskStatus `json:"status"`
}

type outboundMsg struct {
	data []byte
}

type extConn struct {
	id      uint64
	ws      *websocket.Conn
	sendCh  chan outboundMsg
	done    chan struct{}
	closeMu sync.Mutex
	closed  bool
}

func newExtConn(id uint64, ws *websocket.Conn) *extConn {
	return &extConn{
		id:     id,
		ws:     ws,
		sendCh: make(chan outboundMsg, 64),
		done:   make(chan struct{}),
	}
}

func (c *extConn) send(env protocol.Envelope) error {
	b, err := json.Marshal(env)
	if err != nil {
		return err
	}
	select {
	case <-c.done:
		return protocol.NewError(protocol.ErrExtensionDisconnected, "extension connection closed")
	case c.sendCh <- outboundMsg{data: b}:
		return nil
	default:
		return errors.New("extension send queue full")
	}
}

func (c *extConn) close(code websocket.StatusCode, reason string) {
	c.closeMu.Lock()
	if c.closed {
		c.closeMu.Unlock()
		return
	}
	c.closed = true
	close(c.done)
	c.closeMu.Unlock()

	if code == 0 {
		_ = c.ws.CloseNow()
	} else {
		_ = c.ws.Close(code, reason)
	}
}

func (c *extConn) writeLoop(ctx context.Context, writeTimeout time.Duration, logger *slog.Logger) {
	for {
		select {
		case <-ctx.Done():
			c.close(websocket.StatusGoingAway, "server shutting down")
			return
		case <-c.done:
			return
		case msg := <-c.sendCh:
			wctx, cancel := context.WithTimeout(ctx, writeTimeout)
			err := c.ws.Write(wctx, websocket.MessageText, msg.data)
			cancel()
			if err != nil {
				logger.Debug("ws write failed", "conn_id", c.id, "error", err)
				c.close(websocket.StatusInternalError, "write error")
				return
			}
		}
	}
}

type rpcWaiter struct {
	ch chan protocol.Envelope
}

type genWaiter struct {
	taskID     string
	onProgress func(protocol.TaskProgressPayload)
	done       chan genOutcome
	once       sync.Once
}

func (w *genWaiter) finish(out genOutcome) {
	w.once.Do(func() {
		w.done <- out
		close(w.done)
	})
}

type genOutcome struct {
	result *ChatResult
	err    error
}

// Hub manages the active Chrome Extension WebSocket connection, Tab Lock FSM,
// inflight request matching, and async TaskStore synchronization.
type Hub struct {
	rootCtx    context.Context
	cancelRoot context.CancelFunc

	token          string
	originPatterns []string
	logger         *slog.Logger
	tasks          *TaskStore

	authTimeout            time.Duration
	readDeadline           time.Duration
	writeTimeout           time.Duration
	ackTimeout             time.Duration
	rpcTimeout             time.Duration
	abortGraceTimeout      time.Duration
	disconnectGraceTimeout time.Duration
	maxReadLimit           int64

	mu                 sync.Mutex
	nextConnID         uint64
	activeConn         *extConn
	activeConnID       uint64
	connected          bool
	extensionVersion   string
	targetTabID        int
	lockState          protocol.LockState
	lockTabID          int
	activeReqID        string
	activeReqConnID    uint64
	activeTaskID       string
	disconnectGraceGen uint64

	rpcWaiters  map[string]*rpcWaiter
	genWaiters  map[string]*genWaiter
	abortedReqs map[string]struct{}
}

// New creates a Hub configured with opts.
func New(opts Options) *Hub {
	ctx, cancel := context.WithCancel(context.Background())
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	tasks := opts.Tasks
	if tasks == nil {
		tasks = NewTaskStore()
	}

	h := &Hub{
		rootCtx:                ctx,
		cancelRoot:             cancel,
		token:                  opts.Token,
		originPatterns:         append([]string(nil), opts.OriginPatterns...),
		logger:                 logger,
		tasks:                  tasks,
		authTimeout:            withDefault(opts.AuthTimeout, DefaultAuthTimeout),
		readDeadline:           withDefault(opts.ReadDeadline, DefaultReadDeadline),
		writeTimeout:           withDefault(opts.WriteTimeout, DefaultWriteTimeout),
		ackTimeout:             withDefault(opts.AckTimeout, DefaultAckTimeout),
		rpcTimeout:             withDefault(opts.RPCTimeout, DefaultRPCTimeout),
		abortGraceTimeout:      withDefault(opts.AbortGraceTimeout, DefaultAbortGraceTimeout),
		disconnectGraceTimeout: withDefault(opts.DisconnectGraceTimeout, DefaultDisconnectGraceTimeout),
		maxReadLimit:           opts.MaxReadLimit,
		lockState:              protocol.LockIdle,
		rpcWaiters:             make(map[string]*rpcWaiter),
		genWaiters:             make(map[string]*genWaiter),
		abortedReqs:            make(map[string]struct{}),
	}
	if h.maxReadLimit <= 0 {
		h.maxReadLimit = DefaultWSReadLimit
	}
	return h
}

func withDefault(v, d time.Duration) time.Duration {
	if v <= 0 {
		return d
	}
	return v
}

// Close shuts down the Hub and closes any active WebSocket connection.
func (h *Hub) Close() {
	h.cancelRoot()

	h.mu.Lock()
	conn := h.activeConn
	h.activeConn = nil
	h.connected = false
	h.mu.Unlock()

	if conn != nil {
		conn.close(websocket.StatusGoingAway, "bridge shutting down")
	}
}

// Tasks returns the Hub's in-memory TaskStore.
func (h *Hub) Tasks() *TaskStore {
	return h.tasks
}

// Snapshot returns connection status and current Tab Lock state without sending an RPC.
func (h *Hub) Snapshot() (connected bool, lockState protocol.LockState, targetTabID int, extVersion string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.connected, h.lockState, h.targetTabID, h.extensionVersion
}

// ServeWS handles WebSocket upgrade, Origin validation, first-frame auth.verify, and message dispatch.
func (h *Hub) ServeWS(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		OriginPatterns: h.originPatterns,
	})
	if err != nil {
		h.logger.Warn("ws accept failed", "origin", r.Header.Get("Origin"), "error", err)
		return
	}
	ws.SetReadLimit(h.maxReadLimit)

	authID, err := h.authenticateConn(ws)
	if err != nil {
		h.logger.Warn("ws auth failed", "error", err)
		_ = ws.Close(websocket.StatusPolicyViolation, "authentication failed")
		return
	}

	h.mu.Lock()
	h.nextConnID++
	connID := h.nextConnID
	oldConn := h.activeConn
	conn := newExtConn(connID, ws)
	h.activeConn = conn
	h.activeConnID = connID
	h.connected = true
	h.disconnectGraceGen++
	h.mu.Unlock()

	if oldConn != nil {
		go oldConn.close(websocket.StatusNormalClosure, "replaced by newer extension connection")
	}

	h.logger.Info("extension authenticated", "conn_id", connID)

	go conn.writeLoop(h.rootCtx, h.writeTimeout, h.logger)

	authResp, _ := protocol.NewEnvelope(authID, protocol.TypeResponse, protocol.ActionAuthVerify, protocol.AuthVerifyResponse{
		OK:     true,
		ConnID: connID,
	}, nil)
	if err := conn.send(authResp); err != nil {
		h.cleanupConn(conn)
		return
	}

	h.readLoop(conn)
	h.cleanupConn(conn)
}

func (h *Hub) authenticateConn(ws *websocket.Conn) (string, error) {
	ctx, cancel := context.WithTimeout(h.rootCtx, h.authTimeout)
	defer cancel()

	typ, data, err := ws.Read(ctx)
	if err != nil {
		return "", fmt.Errorf("read first auth frame: %w", err)
	}
	if typ != websocket.MessageText {
		return "", errors.New("first frame must be text")
	}

	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return "", fmt.Errorf("decode auth envelope: %w", err)
	}
	if env.Type != protocol.TypeAuth || env.Action != protocol.ActionAuthVerify {
		return "", fmt.Errorf("unexpected first frame type=%q action=%q", env.Type, env.Action)
	}

	var payload protocol.AuthVerifyPayload
	if err := env.DecodePayload(&payload); err != nil {
		return "", fmt.Errorf("decode auth payload: %w", err)
	}

	if subtle.ConstantTimeCompare([]byte(payload.Token), []byte(h.token)) != 1 {
		errResp, _ := protocol.NewEnvelope(env.ID, protocol.TypeResponse, protocol.ActionAuthVerify, nil,
			protocol.NewError(protocol.ErrUnauthorized, "invalid bridge token"))
		if b, mErr := json.Marshal(errResp); mErr == nil {
			wctx, wcancel := context.WithTimeout(h.rootCtx, h.writeTimeout)
			_ = ws.Write(wctx, websocket.MessageText, b)
			wcancel()
		}
		return "", errors.New("token mismatch")
	}

	return env.ID, nil
}

func (h *Hub) readLoop(conn *extConn) {
	for {
		rctx, cancel := context.WithTimeout(h.rootCtx, h.readDeadline)
		typ, data, err := conn.ws.Read(rctx)
		cancel()
		if err != nil {
			h.logger.Info("extension ws read ended", "conn_id", conn.id, "error", err)
			return
		}
		if typ != websocket.MessageText {
			continue
		}

		var env protocol.Envelope
		if err := json.Unmarshal(data, &env); err != nil {
			h.logger.Warn("invalid ws json envelope", "conn_id", conn.id, "error", err)
			continue
		}

		switch env.Type {
		case protocol.TypePing:
			pong := protocol.Envelope{ID: env.ID, Type: protocol.TypePong}
			_ = conn.send(pong)
		case protocol.TypePong:
			// Read already reset ReadDeadline.
		case protocol.TypeResponse:
			h.handleResponse(env)
		case protocol.TypeEvent:
			h.handleEvent(conn, env)
		default:
			h.logger.Debug("ignoring unexpected envelope type", "conn_id", conn.id, "type", env.Type)
		}
	}
}

func (h *Hub) cleanupConn(conn *extConn) {
	conn.close(websocket.StatusNormalClosure, "connection closed")

	h.mu.Lock()
	if h.activeConnID != conn.id {
		h.mu.Unlock()
		return
	}
	h.activeConn = nil
	h.connected = false

	// Fail any pending synchronous RPC waiters (e.g. status.get, chat.read, chat.send ACK, chat.abort).
	for id, w := range h.rpcWaiters {
		delete(h.rpcWaiters, id)
		errEnv, _ := protocol.NewEnvelope(id, protocol.TypeResponse, "", nil,
			protocol.NewError(protocol.ErrExtensionDisconnected, "extension disconnected before response"))
		select {
		case w.ch <- errEnv:
		default:
		}
	}

	// Wake any synchronous gemini_chat waiters immediately with EXTENSION_DISCONNECTED.
	for id, gw := range h.genWaiters {
		delete(h.genWaiters, id)
		gw.finish(genOutcome{
			err: protocol.NewError(protocol.ErrExtensionDisconnected, "extension disconnected during generation"),
		})
	}

	// If locked (BUSY or ABORTING), keep the lock briefly until state.sync reconciles or grace expires.
	var startGraceTimer bool
	var graceGen uint64
	if h.lockState == protocol.LockBusy || h.lockState == protocol.LockAborting {
		h.disconnectGraceGen++
		graceGen = h.disconnectGraceGen
		startGraceTimer = true
	}
	h.mu.Unlock()

	h.logger.Info("extension connection cleaned up", "conn_id", conn.id)

	if startGraceTimer {
		time.AfterFunc(h.disconnectGraceTimeout, func() {
			h.mu.Lock()
			defer h.mu.Unlock()
			if h.disconnectGraceGen != graceGen || h.connected {
				return
			}
			if h.lockState == protocol.LockBusy || h.lockState == protocol.LockAborting {
				h.logger.Warn("releasing tab lock after disconnect grace timeout", "prev_state", h.lockState, "request_id", h.activeReqID)
				if h.activeTaskID != "" {
					h.tasks.Fail(h.activeTaskID, protocol.NewError(protocol.ErrExtensionDisconnected, "extension disconnected and did not reconnect in time"))
				}
				h.resetLockLocked()
			}
		})
	}
}

func (h *Hub) handleResponse(env protocol.Envelope) {
	h.mu.Lock()
	w, ok := h.rpcWaiters[env.ID]
	if ok {
		delete(h.rpcWaiters, env.ID)
	}
	h.mu.Unlock()

	if ok {
		select {
		case w.ch <- env:
		default:
		}
	}
}

func (h *Hub) handleEvent(conn *extConn, env protocol.Envelope) {
	switch env.Action {
	case protocol.ActionStateSync:
		h.handleStateSync(conn, env)
	case protocol.ActionTaskProgress:
		h.handleTaskProgress(env)
	case protocol.ActionTaskCompleted:
		h.handleTaskCompleted(env)
	case protocol.ActionTaskFailed:
		h.handleTaskFailed(env)
	default:
		h.logger.Debug("unhandled extension event", "action", env.Action)
	}
}

func (h *Hub) handleStateSync(conn *extConn, env protocol.Envelope) {
	var p protocol.StateSyncPayload
	if err := env.DecodePayload(&p); err != nil {
		h.logger.Warn("invalid state.sync payload", "error", err)
		return
	}

	var shouldSendAbort bool
	var abortReqID string
	var abortTabID int

	h.mu.Lock()
	if h.activeConnID != conn.id {
		h.mu.Unlock()
		return
	}
	h.disconnectGraceGen++
	if p.TargetTabID > 0 {
		h.targetTabID = p.TargetTabID
	}
	if p.ExtensionVersion != "" {
		h.extensionVersion = p.ExtensionVersion
	}

	// Reconcile any cached pending_result from chrome.storage.session.
	if p.PendingResult != nil {
		pr := p.PendingResult
		taskID := pr.TaskID
		if taskID == "" && pr.RequestID != "" {
			if tid, ok := h.tasks.FindByRequestID(pr.RequestID); ok {
				taskID = tid
			}
		}
		_, aborted := h.abortedReqs[pr.RequestID]

		if taskID != "" && !aborted {
			switch pr.Status {
			case protocol.TaskCompleted:
				h.tasks.Complete(taskID, protocol.TaskCompletedPayload{
					RequestID:       pr.RequestID,
					TaskID:          taskID,
					TabID:           p.TargetTabID,
					Reply:           pr.Reply,
					ConversationURL: pr.ConversationURL,
					DurationMS:      pr.DurationMS,
				})
			case protocol.TaskFailed:
				h.tasks.Fail(taskID, pr.Error)
			case protocol.TaskAwaitingConfirmation:
				h.tasks.UpdateProgress(taskID, protocol.TaskProgressPayload{
					RequestID:    pr.RequestID,
					TaskID:       taskID,
					TabID:        p.TargetTabID,
					Status:       protocol.TaskAwaitingConfirmation,
					ProgressHint: pr.ProgressHint,
					Reply:        pr.Reply,
				})
			}
		}

		// If the active lock was for this completed/failed request, release it.
		if (pr.Status == protocol.TaskCompleted || pr.Status == protocol.TaskFailed) &&
			(pr.RequestID == h.activeReqID || (taskID != "" && taskID == h.activeTaskID)) {
			h.resetLockLocked()
		}
	}

	// Reconcile Tab Lock against Extension's reported generating flag.
	// Ignore an initial generating=false state.sync from the same connection that already has a
	// newly-dispatched request in flight (connect-time state.sync vs immediate RPC race).
	sameConnInflight := h.activeReqID != "" && h.activeReqConnID == conn.id && p.RequestID == ""
	if !p.Generating {
		if !sameConnInflight && (h.lockState == protocol.LockAborting || h.lockState == protocol.LockBusy) {
			if h.activeTaskID != "" {
				// If an active async task was running and extension now reports idle without pending_result,
				// mark it failed only if it hasn't reached terminal state yet.
				if rec, err := h.tasks.Get(h.activeTaskID); err == nil && !isTerminalStatus(rec.Status) {
					h.tasks.Fail(h.activeTaskID, protocol.NewError(protocol.ErrExtensionDisconnected, "generation interrupted before completion was recorded"))
				}
			}
			h.resetLockLocked()
		}
	} else {
		// Extension reports it IS currently generating.
		if h.lockState == protocol.LockAborting {
			shouldSendAbort = true
			abortReqID = h.activeReqID
			abortTabID = h.lockTabID
		} else if h.lockState == protocol.LockIdle {
			h.lockState = protocol.LockBusy
			h.lockTabID = p.TargetTabID
			h.activeReqID = p.RequestID
			h.activeTaskID = p.TaskID
		}
	}
	h.mu.Unlock()

	if shouldSendAbort {
		go h.dispatchAbort(abortReqID, abortTabID)
	}
}

func (h *Hub) handleTaskProgress(env protocol.Envelope) {
	var p protocol.TaskProgressPayload
	if err := env.DecodePayload(&p); err != nil {
		h.logger.Warn("invalid task.progress payload", "error", err)
		return
	}
	reqID := firstNonEmpty(env.ID, p.RequestID)

	h.mu.Lock()
	if _, aborted := h.abortedReqs[reqID]; aborted {
		h.mu.Unlock()
		return
	}
	gw := h.genWaiters[reqID]
	taskID := p.TaskID
	if taskID == "" && reqID != "" {
		if tid, ok := h.tasks.FindByRequestID(reqID); ok {
			taskID = tid
		}
	}
	h.mu.Unlock()

	if taskID != "" {
		h.tasks.UpdateProgress(taskID, p)
	}
	if gw != nil && gw.onProgress != nil {
		gw.onProgress(p)
	}
}

func (h *Hub) handleTaskCompleted(env protocol.Envelope) {
	var p protocol.TaskCompletedPayload
	if err := env.DecodePayload(&p); err != nil {
		h.logger.Warn("invalid task.completed payload", "error", err)
		return
	}
	reqID := firstNonEmpty(env.ID, p.RequestID)

	h.mu.Lock()
	if _, aborted := h.abortedReqs[reqID]; aborted {
		h.mu.Unlock()
		return
	}
	gw := h.genWaiters[reqID]
	if gw != nil {
		delete(h.genWaiters, reqID)
	}
	taskID := p.TaskID
	if taskID == "" && reqID != "" {
		if tid, ok := h.tasks.FindByRequestID(reqID); ok {
			taskID = tid
		}
	}
	if p.TabID > 0 {
		h.targetTabID = p.TabID
	}
	if h.activeReqID == reqID || (taskID != "" && h.activeTaskID == taskID) {
		h.resetLockLocked()
	}
	h.mu.Unlock()

	if taskID != "" {
		h.tasks.Complete(taskID, p)
	}
	if gw != nil {
		gw.finish(genOutcome{
			result: &ChatResult{
				Reply:           p.Reply,
				ConversationURL: p.ConversationURL,
				DurationMS:      p.DurationMS,
			},
		})
	}
}

func (h *Hub) handleTaskFailed(env protocol.Envelope) {
	var p protocol.TaskFailedPayload
	if err := env.DecodePayload(&p); err != nil {
		h.logger.Warn("invalid task.failed payload", "error", err)
	}
	reqID := firstNonEmpty(env.ID, p.RequestID)

	errBody := env.Error
	if errBody == nil {
		errBody = p.Error
	}
	if errBody == nil {
		errBody = protocol.NewError(protocol.ErrInternal, "task failed")
	}

	h.mu.Lock()
	if _, aborted := h.abortedReqs[reqID]; aborted {
		h.mu.Unlock()
		return
	}
	gw := h.genWaiters[reqID]
	if gw != nil {
		delete(h.genWaiters, reqID)
	}
	taskID := p.TaskID
	if taskID == "" && reqID != "" {
		if tid, ok := h.tasks.FindByRequestID(reqID); ok {
			taskID = tid
		}
	}
	if p.TabID > 0 {
		h.targetTabID = p.TabID
	}
	if h.activeReqID == reqID || (taskID != "" && h.activeTaskID == taskID) {
		h.resetLockLocked()
	}
	h.mu.Unlock()

	if taskID != "" {
		h.tasks.Fail(taskID, errBody)
	}
	if gw != nil {
		gw.finish(genOutcome{err: errBody})
	}
}

func (h *Hub) resetLockLocked() {
	if h.activeReqID != "" {
		delete(h.abortedReqs, h.activeReqID)
	}
	h.lockState = protocol.LockIdle
	h.lockTabID = 0
	h.activeReqID = ""
	h.activeReqConnID = 0
	h.activeTaskID = ""
}

func (h *Hub) sendRPC(ctx context.Context, action string, payload any, timeout time.Duration) (protocol.Envelope, error) {
	reqID := "req_" + uuid.NewString()
	env, err := protocol.NewEnvelope(reqID, protocol.TypeRequest, action, payload, nil)
	if err != nil {
		return protocol.Envelope{}, err
	}

	waiter := &rpcWaiter{ch: make(chan protocol.Envelope, 1)}

	h.mu.Lock()
	conn := h.activeConn
	if !h.connected || conn == nil {
		h.mu.Unlock()
		return protocol.Envelope{}, protocol.NewError(protocol.ErrExtensionDisconnected, "chrome extension is not connected")
	}
	h.rpcWaiters[reqID] = waiter
	h.mu.Unlock()

	if err := conn.send(env); err != nil {
		h.mu.Lock()
		delete(h.rpcWaiters, reqID)
		h.mu.Unlock()
		return protocol.Envelope{}, err
	}

	tCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	select {
	case resp := <-waiter.ch:
		if resp.Error != nil {
			return resp, resp.Error
		}
		return resp, nil
	case <-tCtx.Done():
		h.mu.Lock()
		delete(h.rpcWaiters, reqID)
		h.mu.Unlock()
		return protocol.Envelope{}, tCtx.Err()
	}
}

// Status queries the current bridge and extension status (read-only; never blocked by Tab Lock).
func (h *Hub) Status(ctx context.Context, tabID int) (StatusResult, error) {
	h.mu.Lock()
	connected := h.connected && h.activeConn != nil
	lockState := h.lockState
	cachedTabID := h.targetTabID
	cachedExtVer := h.extensionVersion
	h.mu.Unlock()

	res := StatusResult{
		Connected:        connected,
		ExtensionVersion: cachedExtVer,
		TargetTabID:      cachedTabID,
		LockState:        lockState,
		Busy:             lockState != protocol.LockIdle,
	}
	if !connected {
		return res, nil
	}

	respEnv, err := h.sendRPC(ctx, protocol.ActionStatusGet, protocol.StatusGetPayload{TabID: tabID}, h.rpcTimeout)
	if err != nil {
		var errBody *protocol.ErrorBody
		if errors.As(err, &errBody) {
			if errBody.Code == protocol.ErrExtensionDisconnected {
				res.Connected = false
				return res, nil
			}
			return res, errBody
		}
		return res, err
	}

	var statusResp protocol.StatusGetResponse
	if err := respEnv.DecodePayload(&statusResp); err != nil {
		return res, fmt.Errorf("decode status.get response: %w", err)
	}

	h.mu.Lock()
	if statusResp.TargetTabID > 0 {
		h.targetTabID = statusResp.TargetTabID
	}
	if statusResp.ExtensionVersion != "" {
		h.extensionVersion = statusResp.ExtensionVersion
	}
	res.LockState = h.lockState
	res.Busy = h.lockState != protocol.LockIdle
	h.mu.Unlock()

	if statusResp.ExtensionVersion != "" {
		res.ExtensionVersion = statusResp.ExtensionVersion
	}
	if statusResp.TargetTabID > 0 {
		res.TargetTabID = statusResp.TargetTabID
	}
	res.LoggedIn = statusResp.LoggedIn
	res.CurrentURL = statusResp.CurrentURL
	return res, nil
}

// ReadConversation reads the latest or full visible conversation from the target Gemini tab (read-only).
func (h *Hub) ReadConversation(ctx context.Context, tabID int, latestOnly bool) (protocol.ChatReadResponse, error) {
	respEnv, err := h.sendRPC(ctx, protocol.ActionChatRead, protocol.ChatReadPayload{
		TabID:      tabID,
		LatestOnly: latestOnly,
	}, h.rpcTimeout)
	if err != nil {
		return protocol.ChatReadResponse{}, err
	}

	var out protocol.ChatReadResponse
	if err := respEnv.DecodePayload(&out); err != nil {
		return protocol.ChatReadResponse{}, fmt.Errorf("decode chat.read response: %w", err)
	}
	if out.TabID > 0 {
		h.mu.Lock()
		h.targetTabID = out.TabID
		h.mu.Unlock()
	}
	return out, nil
}

// Chat sends a prompt synchronously, streaming progress via onProgress and cancelling on ctx.Done() or timeout.
func (h *Hub) Chat(
	ctx context.Context,
	req protocol.ChatSendPayload,
	timeout time.Duration,
	onProgress func(protocol.TaskProgressPayload),
) (*ChatResult, error) {
	if timeout <= 0 {
		timeout = 120 * time.Second
	}
	reqID := "req_" + uuid.NewString()
	req.TimeoutMS = timeout.Milliseconds()

	gw := &genWaiter{
		onProgress: onProgress,
		done:       make(chan genOutcome, 1),
	}

	if err := h.dispatchChatSend(ctx, reqID, "", req, gw); err != nil {
		return nil, err
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case out := <-gw.done:
		return out.result, out.err
	case <-timer.C:
		h.abortActiveRequest(reqID, true)
		return nil, protocol.NewError(protocol.ErrGenerationTimeout, fmt.Sprintf("gemini generation exceeded %s timeout", timeout))
	case <-ctx.Done():
		h.abortActiveRequest(reqID, false)
		return nil, ctx.Err()
	}
}

// StartTask acquires the Tab Lock, dispatches chat.send with a new task_id, and returns once ACKed.
func (h *Hub) StartTask(ctx context.Context, req protocol.ChatSendPayload) (*StartTaskResult, error) {
	taskID := uuid.NewString()
	reqID := "req_" + uuid.NewString()
	req.TaskID = taskID

	h.tasks.Create(taskID, reqID, req.TabID)

	if err := h.dispatchChatSend(ctx, reqID, taskID, req, nil); err != nil {
		var errBody *protocol.ErrorBody
		if errors.As(err, &errBody) {
			h.tasks.Fail(taskID, errBody)
		} else {
			h.tasks.Fail(taskID, protocol.NewError(protocol.ErrInternal, err.Error()))
		}
		return nil, err
	}

	return &StartTaskResult{
		TaskID: taskID,
		Status: protocol.TaskRunning,
	}, nil
}

// GetTask queries the in-memory TaskStore for a task by taskID (read-only).
func (h *Hub) GetTask(taskID string) (*TaskRecord, error) {
	return h.tasks.Get(taskID)
}

func (h *Hub) dispatchChatSend(ctx context.Context, reqID, taskID string, req protocol.ChatSendPayload, gw *genWaiter) error {
	env, err := protocol.NewEnvelope(reqID, protocol.TypeRequest, protocol.ActionChatSend, req, nil)
	if err != nil {
		return err
	}
	ackWaiter := &rpcWaiter{ch: make(chan protocol.Envelope, 1)}

	h.mu.Lock()
	if !h.connected || h.activeConn == nil {
		h.mu.Unlock()
		return protocol.NewError(protocol.ErrExtensionDisconnected, "chrome extension is not connected")
	}
	if h.lockState != protocol.LockIdle {
		state := h.lockState
		h.mu.Unlock()
		return protocol.NewError(protocol.ErrTabBusy, fmt.Sprintf("target Gemini tab is currently %s", state))
	}

	conn := h.activeConn
	h.lockState = protocol.LockBusy
	h.lockTabID = req.TabID
	h.activeReqID = reqID
	h.activeReqConnID = conn.id
	h.activeTaskID = taskID
	h.rpcWaiters[reqID] = ackWaiter
	if gw != nil {
		h.genWaiters[reqID] = gw
	}
	h.mu.Unlock()

	releaseOnError := func() {
		h.mu.Lock()
		delete(h.rpcWaiters, reqID)
		delete(h.genWaiters, reqID)
		if h.activeReqID == reqID {
			h.resetLockLocked()
		}
		h.mu.Unlock()
	}

	if err := conn.send(env); err != nil {
		releaseOnError()
		return err
	}

	ackCtx, cancel := context.WithTimeout(ctx, h.ackTimeout)
	defer cancel()

	select {
	case resp := <-ackWaiter.ch:
		if resp.Error != nil {
			releaseOnError()
			return resp.Error
		}
		var ack protocol.ChatSendAck
		if err := resp.DecodePayload(&ack); err != nil {
			releaseOnError()
			return fmt.Errorf("decode chat.send ack: %w", err)
		}
		if !ack.Accepted {
			releaseOnError()
			return protocol.NewError(protocol.ErrInternal, "extension rejected chat.send without error body")
		}
		h.mu.Lock()
		if ack.TabID > 0 {
			h.targetTabID = ack.TabID
			h.lockTabID = ack.TabID
		}
		h.mu.Unlock()
		if taskID != "" && ack.TabID > 0 {
			h.tasks.UpdateTabID(taskID, ack.TabID)
		}
		return nil
	case <-ackCtx.Done():
		// If the caller cancelled or ACK timed out while waiting, trigger abort cleanup cleanly.
		if ctx.Err() != nil {
			h.abortActiveRequest(reqID, false)
			return ctx.Err()
		}
		releaseOnError()
		return protocol.NewError(protocol.ErrGenerationTimeout, "timed out waiting for extension ACK")
	}
}

func (h *Hub) abortActiveRequest(reqID string, isTimeout bool) {
	h.mu.Lock()
	h.abortedReqs[reqID] = struct{}{}
	delete(h.rpcWaiters, reqID)
	delete(h.genWaiters, reqID)

	if h.activeReqID != reqID {
		h.mu.Unlock()
		return
	}
	if h.lockState == protocol.LockBusy {
		h.lockState = protocol.LockAborting
	}
	tabID := h.lockTabID
	taskID := h.activeTaskID
	h.mu.Unlock()

	if taskID != "" {
		if isTimeout {
			h.tasks.Fail(taskID, protocol.NewError(protocol.ErrGenerationTimeout, "task exceeded timeout"))
		} else {
			h.tasks.Abort(taskID)
		}
	}

	go h.dispatchAbort(reqID, tabID)
}

func (h *Hub) dispatchAbort(reqID string, tabID int) {
	ctx, cancel := context.WithTimeout(h.rootCtx, h.abortGraceTimeout)
	defer cancel()

	_, err := h.sendRPC(ctx, protocol.ActionChatAbort, protocol.ChatAbortPayload{
		TabID:     tabID,
		RequestID: reqID,
	}, h.abortGraceTimeout)
	if err != nil {
		h.logger.Warn("chat.abort did not complete cleanly before grace timeout", "request_id", reqID, "error", err)
	}

	h.mu.Lock()
	if h.lockState == protocol.LockAborting && h.activeReqID == reqID {
		h.resetLockLocked()
	}
	h.mu.Unlock()
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
