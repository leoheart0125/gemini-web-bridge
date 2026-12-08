# ADR-001: Chrome Extension 長時程任務通訊模型（ACK + Event 串流）

- **狀態**：Accepted
- **日期**：2026-12-07

## 背景（Context）
網頁版 Gemini 的一般對話可能耗時 1–5 分鐘，而 Extended Thinking 或 Deep Research 更可達 3–15 分鐘。若 `background.js` 呼叫單次 `chrome.tabs.sendMessage` 並 `await` 直到整段生成完畢，Chrome MV3 訊息通道極易因超時、分頁導航或 Service Worker 回收而拋出 `The message port closed before a response was received`。

## 決策（Decision）
採行「**命令立即 ACK + 事件主動回報**」的非同步通訊模型：
1. `background.js` 送出 `chat.send` 給 `content.js` 後，`content.js` 在完成前置檢查、注入文字並點擊送出後**立即回傳 ACK**（`{accepted: true}`）。
2. 生成過程中，`content.js` 透過 `chrome.runtime.sendMessage`（或長連線 Port）主動向 `background.js` 推播 `task.progress`（每 2–5 秒或階段變化節流一次）、`task.completed` 與 `task.failed` 事件，再由 `background.js` 轉發至 Go WebSocket Hub。
3. Go Hub 收到 `task.progress` 時同步轉為 MCP `notifications/progress` 通知給 `agy`，維持 HTTP SSE 連線活性。

## 影響與權衡（Consequences / Trade-offs）
- **優點**：徹底避開 MV3 `tabs.sendMessage` 長等待斷線風險，並支援 15 分鐘以上的 Deep Research 與即時進度回饋。
- **代價**：`background.js`、`content.js` 與 Go Hub 必須共同維護 `request_id` / `task_id` 關聯、事件節流與 `chrome.storage.session` 暫存機制，邏輯較單純 RPC 複雜。
