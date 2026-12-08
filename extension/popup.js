(() => {
  "use strict";

  const WS_STATUS_LABELS = {
    connected: "Connected",
    authenticating: "Authenticating...",
    connecting: "Connecting...",
    reconnecting: "Reconnecting...",
    token_required: "Token Required",
    auth_error: "Auth Error",
    disconnected: "Disconnected"
  };

  const elements = {
    extVersion: document.getElementById("extVersion"),
    wsDot: document.getElementById("wsDot"),
    wsStatusText: document.getElementById("wsStatusText"),
    targetTabText: document.getElementById("targetTabText"),
    lockStateText: document.getElementById("lockStateText"),
    extIdText: document.getElementById("extIdText"),
    errorBanner: document.getElementById("errorBanner"),
    serverUrlInput: document.getElementById("serverUrlInput"),
    sharedTokenInput: document.getElementById("sharedTokenInput"),
    saveBtn: document.getElementById("saveBtn"),
    reconnectBtn: document.getElementById("reconnectBtn"),
    testStatusBtn: document.getElementById("testStatusBtn"),
    testOutput: document.getElementById("testOutput")
  };

  function renderStatus(status, { updateInputs = false } = {}) {
    if (!status) return;

    elements.extVersion.textContent = `v${status.extensionVersion || "0.2.1"}`;
    elements.extIdText.textContent = status.extensionId || chrome.runtime.id;
    elements.extIdText.title = status.extensionId || chrome.runtime.id;

    const wsState = status.wsStatus || "disconnected";
    elements.wsDot.className = `dot ${wsState}`;
    elements.wsStatusText.textContent = WS_STATUS_LABELS[wsState] || wsState;

    if (status.targetTabId) {
      elements.targetTabText.textContent = `#${status.targetTabId}`;
      elements.targetTabText.title = status.targetTabUrl || "";
    } else {
      elements.targetTabText.textContent = "None (open gemini.google.com)";
      elements.targetTabText.title = "";
    }

    const lockLabel = status.generating ? "BUSY" : status.lockState || "IDLE";
    elements.lockStateText.textContent = lockLabel;

    if (status.lastError) {
      elements.errorBanner.style.display = "block";
      elements.errorBanner.textContent = status.lastError;
    } else {
      elements.errorBanner.style.display = "none";
      elements.errorBanner.textContent = "";
    }

    if (updateInputs) {
      elements.serverUrlInput.value = status.serverUrl || "ws://127.0.0.1:18765/ws";
      elements.sharedTokenInput.value = status.sharedToken || "";
    }
  }

  async function refreshStatus({ updateInputs = false } = {}) {
    const resp = await chrome.runtime.sendMessage({ action: "popup.getStatus" });
    if (resp && resp.ok) {
      renderStatus(resp.status, { updateInputs });
    }
  }

  elements.saveBtn.addEventListener("click", async () => {
    const serverUrl = elements.serverUrlInput.value.trim();
    const sharedToken = elements.sharedTokenInput.value.trim();
    const resp = await chrome.runtime.sendMessage({
      action: "popup.saveSettings",
      serverUrl,
      sharedToken
    });
    if (resp && resp.ok) {
      renderStatus(resp.status, { updateInputs: true });
    }
  });

  elements.reconnectBtn.addEventListener("click", async () => {
    const serverUrl = elements.serverUrlInput.value.trim();
    const sharedToken = elements.sharedTokenInput.value.trim();
    const resp = await chrome.runtime.sendMessage({
      action: "popup.reconnect",
      serverUrl,
      sharedToken
    });
    if (resp && resp.ok) {
      renderStatus(resp.status, { updateInputs: true });
    }
  });

  elements.testStatusBtn.addEventListener("click", async () => {
    elements.testOutput.style.display = "block";
    elements.testOutput.textContent = "Testing...";
    const resp = await chrome.runtime.sendMessage({ action: "popup.testStatus" });
    if (resp && resp.ok) {
      renderStatus(resp.popupStatus);
      elements.testOutput.textContent = JSON.stringify(
        {
          wsStatus: resp.popupStatus.wsStatus,
          tabStatus: resp.tabStatus
        },
        null,
        2
      );
    } else {
      elements.testOutput.textContent = `Error: ${(resp && resp.error) || "unknown error"}`;
    }
  });

  chrome.runtime.onMessage.addListener((msg) => {
    if (msg && msg.action === "popup.statusUpdated" && msg.status) {
      renderStatus(msg.status, { updateInputs: false });
    }
  });

  if (chrome.storage && chrome.storage.onChanged) {
    chrome.storage.onChanged.addListener((changes, areaName) => {
      if (areaName !== "session") {
        return;
      }
      if (
        changes.ws_status ||
        changes.last_error ||
        changes.target_tab_id ||
        changes.lock_state ||
        changes.generating
      ) {
        refreshStatus({ updateInputs: false }).catch(() => {});
      }
    });
  }

  document.addEventListener("DOMContentLoaded", () => {
    refreshStatus({ updateInputs: true }).catch((err) => {
      elements.errorBanner.style.display = "block";
      elements.errorBanner.textContent = err instanceof Error ? err.message : String(err);
    });
  });
})();
