(() => {
  "use strict";

  const DEFAULT_SERVER_URL = "ws://127.0.0.1:18765/ws";
  const GEMINI_URL_PATTERN = "https://gemini.google.com/*";
  const GEMINI_ORIGIN = "https://gemini.google.com/";
  const KEEPALIVE_INTERVAL_MS = 20000;
  const BACKOFF_DELAYS_MS = [1000, 2000, 4000, 8000, 16000];
  const RECONNECT_ALARM_NAME = "gemini-bridge-reconnect";
  const RECONNECT_ALARM_PERIOD_MIN = 0.5;
  const EXTENSION_VERSION = chrome.runtime.getManifest().version;

  let ws = null;
  let wsStatus = "disconnected"; // disconnected | token_required | connecting | authenticating | connected | reconnecting | auth_error
  let lastError = null;
  let authRequestId = null;
  let activeAttemptToken = "";
  let keepaliveTimer = null;
  let reconnectTimer = null;
  let reconnectAttempt = 0;
  let lastConnectedAt = null;
  let lastPongAt = null;
  let initialized = false;
  const statusChangeWaiters = new Set();

  function generateId(prefix = "msg") {
    if (typeof crypto !== "undefined" && typeof crypto.randomUUID === "function") {
      return `${prefix}_${crypto.randomUUID()}`;
    }
    return `${prefix}_${Date.now()}_${Math.random().toString(36).slice(2, 10)}`;
  }

  function isGeminiUrl(url) {
    return typeof url === "string" && url.startsWith(GEMINI_ORIGIN);
  }

  function sanitizeServerUrl(rawUrl) {
    const trimmed = typeof rawUrl === "string" ? rawUrl.trim() : "";
    if (!trimmed) {
      return DEFAULT_SERVER_URL;
    }
    try {
      const parsed = new URL(trimmed);
      if (parsed.protocol !== "ws:" && parsed.protocol !== "wss:") {
        return DEFAULT_SERVER_URL;
      }
      // Strip any accidental query parameters or credentials from WS URL.
      parsed.search = "";
      parsed.username = "";
      parsed.password = "";
      return parsed.toString();
    } catch {
      return DEFAULT_SERVER_URL;
    }
  }

  async function getLocalConfig() {
    const data = await chrome.storage.local.get({
      serverUrl: DEFAULT_SERVER_URL,
      sharedToken: ""
    });
    return {
      serverUrl: sanitizeServerUrl(data.serverUrl),
      sharedToken: typeof data.sharedToken === "string" ? data.sharedToken : ""
    };
  }

  async function getSessionState() {
    return chrome.storage.session.get({
      target_tab_id: null,
      inflight_request_id: null,
      inflight_task_id: null,
      generating: false,
      lock_state: "IDLE",
      pending_result: null,
      ws_status: "disconnected",
      last_error: "",
      auth_blocked_token: null
    });
  }

  async function updateSessionState(patch) {
    await chrome.storage.session.set(patch);
  }

  function notifyStatusWaiters() {
    for (const notify of statusChangeWaiters) {
      try {
        notify(wsStatus);
      } catch {
        // ignore
      }
    }
  }

  function broadcastPopupStatus() {
    buildPopupStatus()
      .then((status) =>
        chrome.runtime.sendMessage({ action: "popup.statusUpdated", status }).catch(() => {})
      )
      .catch(() => {});
  }

  async function setWsState(newStatus, errorMsg = null, extraSession = {}) {
    wsStatus = newStatus;
    lastError = errorMsg || null;
    notifyStatusWaiters();
    await updateSessionState({
      ws_status: wsStatus,
      last_error: lastError || "",
      ...extraSession
    });
    broadcastPopupStatus();
  }

  function waitForHandshakeSettle(timeoutMs = 1500) {
    if (wsStatus !== "connecting" && wsStatus !== "authenticating") {
      return Promise.resolve();
    }
    return new Promise((resolve) => {
      let timer = null;
      const done = () => {
        statusChangeWaiters.delete(onChange);
        if (timer !== null) {
          clearTimeout(timer);
          timer = null;
        }
        resolve();
      };
      const onChange = (status) => {
        if (status !== "connecting" && status !== "authenticating") {
          done();
        }
      };
      statusChangeWaiters.add(onChange);
      timer = setTimeout(done, timeoutMs);
    });
  }

  function clearKeepalive() {
    if (keepaliveTimer !== null) {
      clearInterval(keepaliveTimer);
      keepaliveTimer = null;
    }
  }

  function clearReconnectTimer() {
    if (reconnectTimer !== null) {
      clearTimeout(reconnectTimer);
      reconnectTimer = null;
    }
  }

  function startKeepalive() {
    clearKeepalive();
    keepaliveTimer = setInterval(() => {
      if (ws && ws.readyState === WebSocket.OPEN && wsStatus === "connected") {
        sendWs({ type: "ping" });
      }
    }, KEEPALIVE_INTERVAL_MS);
  }

  function sendWs(envelope) {
    if (!ws || ws.readyState !== WebSocket.OPEN) {
      return false;
    }
    try {
      ws.send(JSON.stringify(envelope));
      return true;
    } catch (err) {
      lastError = err instanceof Error ? err.message : String(err);
      return false;
    }
  }

  function sendResponse(id, action, payload = {}, error = null) {
    return sendWs({
      id,
      type: "response",
      action,
      payload: error ? null : payload,
      error
    });
  }

  async function ensureReconnectAlarm() {
    try {
      const existing = await chrome.alarms.get(RECONNECT_ALARM_NAME);
      if (!existing) {
        chrome.alarms.create(RECONNECT_ALARM_NAME, {
          periodInMinutes: RECONNECT_ALARM_PERIOD_MIN
        });
      }
    } catch {
      chrome.alarms.create(RECONNECT_ALARM_NAME, {
        periodInMinutes: RECONNECT_ALARM_PERIOD_MIN
      });
    }
  }

  function scheduleBackoffReconnect() {
    clearReconnectTimer();
    const idx = Math.min(reconnectAttempt, BACKOFF_DELAYS_MS.length - 1);
    const delayMs = BACKOFF_DELAYS_MS[idx];
    reconnectAttempt += 1;
    setWsState("reconnecting", lastError).catch(() => {});
    reconnectTimer = setTimeout(() => {
      reconnectTimer = null;
      connectWebSocket({ resetBackoff: false, manual: false });
    }, delayMs);
  }

  async function findExistingTabById(tabId) {
    if (typeof tabId !== "number" || tabId <= 0) {
      return null;
    }
    try {
      const tab = await chrome.tabs.get(tabId);
      if (tab && isGeminiUrl(tab.url)) {
        return tab;
      }
      return null;
    } catch {
      return null;
    }
  }

  async function resolveTargetTab(requestedTabId) {
    if (typeof requestedTabId === "number" && requestedTabId > 0) {
      const explicitTab = await findExistingTabById(requestedTabId);
      if (!explicitTab) {
        return null;
      }
      await updateSessionState({ target_tab_id: explicitTab.id });
      return explicitTab;
    }

    const session = await getSessionState();
    if (typeof session.target_tab_id === "number") {
      const boundTab = await findExistingTabById(session.target_tab_id);
      if (boundTab) {
        return boundTab;
      }
    }

    // Never steal focus and never open a new tab.
    const tabs = await chrome.tabs.query({ url: GEMINI_URL_PATTERN });
    const validTabs = tabs.filter((t) => typeof t.id === "number" && isGeminiUrl(t.url));
    if (validTabs.length === 0) {
      await updateSessionState({ target_tab_id: null });
      return null;
    }

    const chosen = validTabs.find((t) => t.active) || validTabs[0];
    await updateSessionState({ target_tab_id: chosen.id });
    return chosen;
  }

  async function ensureContentScript(tabId) {
    try {
      const pingResp = await chrome.tabs.sendMessage(tabId, { action: "bridge.ping" });
      if (pingResp && pingResp.pong) {
        return;
      }
    } catch (err) {
      const msg = err instanceof Error ? err.message : String(err);
      const needsInject =
        msg.includes("Receiving end does not exist") ||
        msg.includes("Could not establish connection");
      if (!needsInject) {
        throw err;
      }
    }

    await chrome.scripting.executeScript({
      target: { tabId },
      files: ["content.js"]
    });

    const verifyResp = await chrome.tabs.sendMessage(tabId, { action: "bridge.ping" });
    if (!verifyResp || !verifyResp.pong) {
      throw new Error("Content script failed ping after re-injection");
    }
  }

  async function sendToContent(tabId, message) {
    await ensureContentScript(tabId);
    return chrome.tabs.sendMessage(tabId, message);
  }

  async function sendStateSync() {
    const session = await getSessionState();
    let targetTabId = session.target_tab_id;
    let generating = Boolean(session.generating);

    const resolvedTab = await resolveTargetTab(targetTabId);
    targetTabId = resolvedTab ? resolvedTab.id : null;

    if (resolvedTab) {
      try {
        const status = await sendToContent(resolvedTab.id, { action: "status.get" });
        if (status && typeof status.generating === "boolean") {
          generating = status.generating;
          await updateSessionState({
            generating,
            lock_state: generating ? "BUSY" : "IDLE"
          });
        }
      } catch {
        // Keep session state if tab is temporarily unready (e.g. still loading).
      }
    } else if (generating) {
      generating = false;
      await updateSessionState({
        generating: false,
        lock_state: "IDLE",
        inflight_request_id: null,
        inflight_task_id: null
      });
    }

    const pendingResult = session.pending_result || null;
    const syncPayload = {
      target_tab_id: targetTabId || 0,
      extension_version: EXTENSION_VERSION,
      generating,
      request_id: session.inflight_request_id || "",
      task_id: session.inflight_task_id || ""
    };
    if (pendingResult) {
      syncPayload.pending_result = pendingResult;
    }

    const syncSent = sendWs({
      id: generateId("sync"),
      type: "event",
      action: "state.sync",
      payload: syncPayload
    });

    if (syncSent && pendingResult) {
      await updateSessionState({ pending_result: null });
    }
  }

  async function handleStatusGet(msg) {
    const requestedTabId = msg?.payload?.tab_id;
    const tab = await resolveTargetTab(requestedTabId);
    const session = await getSessionState();

    if (!tab) {
      return {
        ok: true,
        payload: {
          extension_version: EXTENSION_VERSION,
          target_tab_id: 0,
          logged_in: false,
          generating: false,
          current_url: ""
        },
        error: null
      };
    }

    try {
      const contentStatus = await sendToContent(tab.id, { action: "status.get" });
      const generating = Boolean(contentStatus?.generating ?? session.generating);
      return {
        ok: true,
        payload: {
          extension_version: EXTENSION_VERSION,
          target_tab_id: tab.id,
          logged_in: Boolean(contentStatus?.logged_in),
          generating,
          current_url: contentStatus?.current_url || tab.url || ""
        },
        error: null
      };
    } catch (err) {
      return {
        ok: true,
        payload: {
          extension_version: EXTENSION_VERSION,
          target_tab_id: tab.id,
          logged_in: false,
          generating: Boolean(session.generating),
          current_url: tab.url || ""
        },
        error: null
      };
    }
  }

  async function handleChatSend(msg) {
    const payload = msg.payload || {};
    const tab = await resolveTargetTab(payload.tab_id);
    if (!tab) {
      sendResponse(msg.id, msg.action, null, {
        code: "NO_GEMINI_TAB",
        message: "No open https://gemini.google.com/* tab found in Chrome."
      });
      return;
    }

    await updateSessionState({
      target_tab_id: tab.id,
      inflight_request_id: msg.id,
      inflight_task_id: payload.task_id || "",
      generating: true,
      lock_state: "BUSY",
      pending_result: null
    });

    try {
      const ack = await sendToContent(tab.id, {
        action: "chat.send",
        request_id: msg.id,
        task_id: payload.task_id || "",
        payload
      });

      if (!ack || !ack.ok) {
        await updateSessionState({
          inflight_request_id: null,
          inflight_task_id: null,
          generating: false,
          lock_state: "IDLE"
        });
        sendResponse(
          msg.id,
          msg.action,
          null,
          (ack && ack.error) || {
            code: "SELECTOR_NOT_FOUND",
            message: "Content script rejected chat.send without details."
          }
        );
        return;
      }

      sendResponse(msg.id, msg.action, {
        accepted: true,
        tab_id: tab.id
      });
    } catch (err) {
      await updateSessionState({
        inflight_request_id: null,
        inflight_task_id: null,
        generating: false,
        lock_state: "IDLE"
      });
      sendResponse(msg.id, msg.action, null, {
        code: "SELECTOR_NOT_FOUND",
        message: err instanceof Error ? err.message : String(err)
      });
    }
  }

  async function handleChatAbort(msg) {
    const payload = msg.payload || {};
    const tab = await resolveTargetTab(payload.tab_id);

    await updateSessionState({ lock_state: "ABORTING" });

    if (!tab) {
      await updateSessionState({
        inflight_request_id: null,
        inflight_task_id: null,
        generating: false,
        lock_state: "IDLE"
      });
      sendResponse(msg.id, msg.action, { aborted: true, idle: true });
      return;
    }

    try {
      const resp = await sendToContent(tab.id, {
        action: "chat.abort",
        request_id: payload.request_id || msg.id
      });
      await updateSessionState({
        inflight_request_id: null,
        inflight_task_id: null,
        generating: false,
        lock_state: "IDLE"
      });
      sendResponse(msg.id, msg.action, {
        aborted: Boolean(resp?.aborted ?? true),
        idle: Boolean(resp?.idle ?? true),
        tab_id: tab.id
      });
    } catch (err) {
      await updateSessionState({
        inflight_request_id: null,
        inflight_task_id: null,
        generating: false,
        lock_state: "IDLE"
      });
      sendResponse(msg.id, msg.action, null, {
        code: "SELECTOR_NOT_FOUND",
        message: err instanceof Error ? err.message : String(err)
      });
    }
  }

  async function handleChatRead(msg) {
    const payload = msg.payload || {};
    const tab = await resolveTargetTab(payload.tab_id);
    if (!tab) {
      sendResponse(msg.id, msg.action, null, {
        code: "NO_GEMINI_TAB",
        message: "No open https://gemini.google.com/* tab found in Chrome."
      });
      return;
    }

    try {
      const resp = await sendToContent(tab.id, {
        action: "chat.read",
        payload: {
          latest_only: payload.latest_only !== false
        }
      });
      if (!resp || !resp.ok) {
        sendResponse(
          msg.id,
          msg.action,
          null,
          (resp && resp.error) || {
            code: "SELECTOR_NOT_FOUND",
            message: "Failed to read Gemini conversation."
          }
        );
        return;
      }
      sendResponse(msg.id, msg.action, {
        tab_id: tab.id,
        conversation_url: resp.conversation_url || tab.url || "",
        messages: Array.isArray(resp.messages) ? resp.messages : []
      });
    } catch (err) {
      sendResponse(msg.id, msg.action, null, {
        code: "SELECTOR_NOT_FOUND",
        message: err instanceof Error ? err.message : String(err)
      });
    }
  }

  async function handleHubMessage(msg) {
    if (!msg || typeof msg !== "object") {
      return;
    }

    if (msg.type === "pong") {
      lastPongAt = Date.now();
      return;
    }

    if (msg.type === "ping") {
      sendWs(msg.id ? { id: msg.id, type: "pong" } : { type: "pong" });
      return;
    }

    if (wsStatus === "authenticating" && (msg.id === authRequestId || msg.type === "response")) {
      const ok = !msg.error && msg.payload && msg.payload.ok === true;
      if (!ok) {
        const errMsg =
          (msg.error && msg.error.message) || "Shared token rejected by Go Bridge";
        clearKeepalive();
        clearReconnectTimer();
        const failedSocket = ws;
        ws = null;
        if (failedSocket) {
          try {
            failedSocket.onopen = null;
            failedSocket.onmessage = null;
            failedSocket.onerror = null;
            failedSocket.onclose = null;
            failedSocket.close(4001, "auth failed");
          } catch {
            // ignore close error
          }
        }
        await setWsState("auth_error", errMsg, {
          auth_blocked_token: activeAttemptToken
        });
        return;
      }

      reconnectAttempt = 0;
      lastConnectedAt = Date.now();
      lastPongAt = Date.now();
      await setWsState("connected", null, { auth_blocked_token: null });
      startKeepalive();
      await sendStateSync();
      return;
    }

    if (msg.type !== "request") {
      return;
    }

    switch (msg.action) {
      case "status.get": {
        const res = await handleStatusGet(msg);
        sendResponse(msg.id, msg.action, res.payload, res.error);
        break;
      }
      case "chat.send":
        await handleChatSend(msg);
        break;
      case "chat.abort":
        await handleChatAbort(msg);
        break;
      case "chat.read":
        await handleChatRead(msg);
        break;
      default:
        sendResponse(msg.id, msg.action, null, {
          code: "UNSUPPORTED_ACTION",
          message: `Unsupported action: ${msg.action}`
        });
        break;
    }
  }

  function closeCurrentSocket() {
    clearKeepalive();
    if (!ws) {
      return;
    }
    const oldWs = ws;
    ws = null;
    try {
      oldWs.onopen = null;
      oldWs.onmessage = null;
      oldWs.onerror = null;
      oldWs.onclose = null;
      oldWs.close();
    } catch {
      // ignore
    }
  }

  async function connectWebSocket({ resetBackoff = false, force = false, manual = false } = {}) {
    await ensureReconnectAlarm();

    if (force) {
      closeCurrentSocket();
    }

    if (ws && (ws.readyState === WebSocket.OPEN || ws.readyState === WebSocket.CONNECTING)) {
      return;
    }

    clearReconnectTimer();
    if (resetBackoff) {
      reconnectAttempt = 0;
    }

    const { serverUrl, sharedToken } = await getLocalConfig();
    const token = sharedToken.trim();

    // Never open a WebSocket when Shared Token is empty.
    if (!token) {
      closeCurrentSocket();
      await setWsState(
        "token_required",
        "Shared Token not configured. Paste token from ~/.config/gemini-web-bridge/token.",
        { auth_blocked_token: null }
      );
      return;
    }

    // Do not auto-retry a token that was already rejected until user edits/reconnects manually.
    if (!manual) {
      const session = await getSessionState();
      if (session.ws_status === "auth_error" && session.auth_blocked_token === token) {
        if (wsStatus !== "auth_error") {
          wsStatus = "auth_error";
          lastError = session.last_error || "Shared token rejected by Go Bridge";
          notifyStatusWaiters();
        }
        return;
      }
    }

    activeAttemptToken = token;
    await setWsState("connecting", null, { auth_blocked_token: null });

    let socket;
    try {
      socket = new WebSocket(serverUrl);
    } catch (err) {
      lastError = err instanceof Error ? err.message : String(err);
      scheduleBackoffReconnect();
      return;
    }

    ws = socket;

    socket.onopen = () => {
      if (ws !== socket) {
        return;
      }
      setWsState("authenticating", null).catch(() => {});
      authRequestId = generateId("auth");
      sendWs({
        id: authRequestId,
        type: "auth",
        action: "auth.verify",
        payload: {
          token,
          extension_version: EXTENSION_VERSION
        }
      });
    };

    socket.onmessage = (event) => {
      if (ws !== socket) {
        return;
      }
      try {
        const parsed = JSON.parse(event.data);
        handleHubMessage(parsed);
      } catch (err) {
        lastError = err instanceof Error ? err.message : String(err);
      }
    };

    socket.onerror = () => {
      if (ws !== socket) {
        return;
      }
      if (!lastError) {
        lastError = "WebSocket connection error";
      }
    };

    socket.onclose = (event) => {
      if (ws !== socket) {
        return;
      }
      clearKeepalive();
      ws = null;
      if (wsStatus === "auth_error" || wsStatus === "token_required") {
        return;
      }
      if (wsStatus === "authenticating" && event && event.code === 1008) {
        setWsState(
          "auth_error",
          lastError || "Shared token rejected by Go Bridge",
          { auth_blocked_token: token }
        ).catch(() => {});
        return;
      }
      scheduleBackoffReconnect();
    };
  }

  async function handleContentEvent(msg, sender) {
    const requestId = msg.request_id || (msg.payload && msg.payload.request_id) || "";
    const taskId = msg.task_id || (msg.payload && msg.payload.task_id) || "";
    const tabId = sender?.tab?.id ?? msg.payload?.tab_id ?? null;

    const payload = {
      ...(msg.payload || {}),
      request_id: requestId,
      task_id: taskId,
      tab_id: tabId || 0
    };
    if (msg.action === "task.failed" && msg.error) {
      payload.error = msg.error;
    }

    const envelope = {
      id: requestId || generateId("evt"),
      type: "event",
      action: msg.action,
      payload,
      error: msg.error || null
    };

    const isTerminal = msg.action === "task.completed" || msg.action === "task.failed";
    if (isTerminal) {
      await updateSessionState({
        generating: false,
        lock_state: "IDLE",
        inflight_request_id: null,
        inflight_task_id: null
      });
    }

    const sent = wsStatus === "connected" && sendWs(envelope);
    if (!sent && isTerminal) {
      await updateSessionState({
        pending_result: {
          request_id: requestId,
          task_id: taskId,
          status: msg.action === "task.completed" ? "completed" : "failed",
          reply: payload.reply || "",
          conversation_url: payload.conversation_url || "",
          progress_hint: payload.progress_hint || "",
          duration_ms: payload.duration_ms || 0,
          error: msg.error || null
        }
      });
    }
  }

  async function buildPopupStatus() {
    const config = await getLocalConfig();
    const session = await getSessionState();
    const tab = await resolveTargetTab(session.target_tab_id);

    const effectiveStatus =
      !config.sharedToken.trim()
        ? "token_required"
        : wsStatus === "disconnected" && session.ws_status === "auth_error"
          ? "auth_error"
          : wsStatus;
    const effectiveError =
      lastError ||
      (effectiveStatus === "token_required"
        ? "Shared Token not configured. Paste token from ~/.config/gemini-web-bridge/token."
        : effectiveStatus === "auth_error"
          ? session.last_error || "Shared token rejected by Go Bridge"
          : null);

    return {
      extensionId: chrome.runtime.id,
      extensionVersion: EXTENSION_VERSION,
      wsStatus: effectiveStatus,
      lastError: effectiveError,
      lastConnectedAt,
      lastPongAt,
      serverUrl: config.serverUrl,
      sharedToken: config.sharedToken,
      targetTabId: tab ? tab.id : null,
      targetTabUrl: tab ? tab.url : "",
      lockState: session.lock_state || "IDLE",
      generating: Boolean(session.generating)
    };
  }

  chrome.runtime.onMessage.addListener((msg, sender, sendResponseToSender) => {
    if (!msg || typeof msg !== "object") {
      return false;
    }

    if (
      msg.action === "task.progress" ||
      msg.action === "task.completed" ||
      msg.action === "task.failed"
    ) {
      handleContentEvent(msg, sender)
        .then(() => sendResponseToSender({ ok: true }))
        .catch((err) =>
          sendResponseToSender({
            ok: false,
            error: err instanceof Error ? err.message : String(err)
          })
        );
      return true;
    }

    if (msg.action === "popup.getStatus") {
      buildPopupStatus()
        .then((status) => sendResponseToSender({ ok: true, status }))
        .catch((err) =>
          sendResponseToSender({
            ok: false,
            error: err instanceof Error ? err.message : String(err)
          })
        );
      return true;
    }

    if (msg.action === "popup.saveSettings") {
      const serverUrl = sanitizeServerUrl(msg.serverUrl);
      const sharedToken = typeof msg.sharedToken === "string" ? msg.sharedToken.trim() : "";
      chrome.storage.local
        .set({ serverUrl, sharedToken })
        .then(() => updateSessionState({ auth_blocked_token: null }))
        .then(() => connectWebSocket({ resetBackoff: true, force: true, manual: true }))
        .then(() => waitForHandshakeSettle())
        .then(() => buildPopupStatus())
        .then((status) => sendResponseToSender({ ok: true, status }))
        .catch((err) =>
          sendResponseToSender({
            ok: false,
            error: err instanceof Error ? err.message : String(err)
          })
        );
      return true;
    }

    if (msg.action === "popup.reconnect") {
      const hasInputs =
        typeof msg.serverUrl === "string" || typeof msg.sharedToken === "string";
      const saveStep = hasInputs
        ? chrome.storage.local.set({
            serverUrl: sanitizeServerUrl(msg.serverUrl),
            sharedToken: typeof msg.sharedToken === "string" ? msg.sharedToken.trim() : ""
          })
        : Promise.resolve();

      saveStep
        .then(() => updateSessionState({ auth_blocked_token: null }))
        .then(() => connectWebSocket({ resetBackoff: true, force: true, manual: true }))
        .then(() => waitForHandshakeSettle())
        .then(() => buildPopupStatus())
        .then((status) => sendResponseToSender({ ok: true, status }))
        .catch((err) =>
          sendResponseToSender({
            ok: false,
            error: err instanceof Error ? err.message : String(err)
          })
        );
      return true;
    }

    if (msg.action === "popup.testStatus") {
      handleStatusGet({})
        .then(async (result) => {
          const popupStatus = await buildPopupStatus();
          sendResponseToSender({
            ok: true,
            popupStatus,
            tabStatus: result.payload
          });
        })
        .catch((err) =>
          sendResponseToSender({
            ok: false,
            error: err instanceof Error ? err.message : String(err)
          })
        );
      return true;
    }

    return false;
  });

  chrome.tabs.onRemoved.addListener(async (tabId) => {
    const session = await getSessionState();
    if (session.target_tab_id !== tabId) {
      return;
    }

    const requestId = session.inflight_request_id;
    const taskId = session.inflight_task_id;
    const wasGenerating = Boolean(session.generating && requestId);

    await updateSessionState({
      target_tab_id: null,
      generating: false,
      lock_state: "IDLE",
      inflight_request_id: null,
      inflight_task_id: null
    });

    if (wasGenerating) {
      const errBody = {
        code: "NO_GEMINI_TAB",
        message: "Target Gemini tab was closed during generation."
      };
      const envelope = {
        id: requestId,
        type: "event",
        action: "task.failed",
        payload: {
          request_id: requestId,
          task_id: taskId || "",
          tab_id: tabId,
          error: errBody
        },
        error: errBody
      };
      const sent = wsStatus === "connected" && sendWs(envelope);
      if (!sent) {
        await updateSessionState({
          pending_result: {
            request_id: requestId,
            task_id: taskId || "",
            status: "failed",
            error: errBody
          }
        });
      }
    }
  });

  chrome.alarms.onAlarm.addListener((alarm) => {
    if (alarm.name !== RECONNECT_ALARM_NAME) {
      return;
    }
    if (
      wsStatus === "connected" ||
      wsStatus === "authenticating" ||
      wsStatus === "connecting" ||
      wsStatus === "auth_error" ||
      wsStatus === "token_required"
    ) {
      return;
    }
    connectWebSocket({ resetBackoff: false, manual: false });
  });

  chrome.runtime.onInstalled.addListener(() => {
    ensureReconnectAlarm().then(() => connectWebSocket({ resetBackoff: true, manual: false }));
  });

  chrome.runtime.onStartup.addListener(() => {
    ensureReconnectAlarm().then(() => connectWebSocket({ resetBackoff: true, manual: false }));
  });

  if (!initialized) {
    initialized = true;
    ensureReconnectAlarm().then(() => connectWebSocket({ resetBackoff: false, manual: false }));
  }
})();
