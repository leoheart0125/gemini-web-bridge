# 統一語言詞彙表（Ubiquitous Language / Glossary）

本文件定義 `gemini-web-bridge` 系統中跨 Go Bridge Daemon、WebSocket 協定、Chrome Extension 與 MCP 介面的核心領域名詞，確保設計文件、程式碼命名與日誌欄位語意一致。

## 核心領域名詞表

| 領域名詞 | 英文標識 | 精確語意與邊界定義 |
| :--- | :--- | :--- |
| **橋接守護行程** | `Bridge Daemon` | 運行於 `127.0.0.1:18765` 的單一常駐 Go 進程，協調上游多個 `MCP Client` 與下游單一活躍的 `Extension Connection`。不永久保存對話內容，僅暫存進行中與近期 `Task`。 |
| **MCP 用戶端實例** | `MCP Client` (`agy`) | 透過 `~/.gemini/config/mcp_config.json` 連線至 `/mcp` 的終端機或工作區進程。多個實例可同時並存並發起唯讀查詢。 |
| **MCP 會話** | `MCP Session` | 單一 `MCP Client` 與 Go MCP Handler 之間由 `Mcp-Session-Id` 識別的邏輯連線週期；受 `SessionTimeout`（30 分鐘）管控，斷線或超時後由 `go-sdk` 自動回收。 |
| **擴充功能連線** | `Extension Connection` | Chrome MV3 Service Worker 與 Go `/ws` 之間唯一活躍且已通過 `auth` 驗證的 WebSocket 實體連線。每次連入分配單調遞增的 `conn_id`（Generation ID），確保舊連線清理時不會誤刪新連線。 |
| **通訊信封** | `Envelope` | Go Hub 與 Chrome Extension 之間透過 WebSocket 傳遞的唯一標準 JSON 訊息外殼，固定包含 `id`、`type`（`auth` \| `request` \| `response` \| `event` \| `ping` \| `pong`）、`action`、`payload` 與 `error`。 |
| **目標分頁** | `Target Tab` | Chrome 中滿足 `https://gemini.google.com/*` 且被綁定用來承接自動化操作的特定瀏覽器分頁（以 Chrome `tab_id` 識別）。若不存在任何符合分頁即回傳 `NO_GEMINI_TAB`，系統不主動開啟新分頁。 |
| **分頁執行鎖** | `Tab Lock` | 針對 `Target Tab` 的寫入互斥鎖，遵循 `IDLE → BUSY → ABORTING → IDLE` 狀態機。同一時間僅允許一個寫入型動作（`gemini_chat` 或 `gemini_start_task`）佔用；唯讀動作（`gemini_status`、`gemini_get_task`、`gemini_read_conversation`）不受阻擋。 |
| **對話輪次 / 生成週期** | `Turn` / `Generation` | 網頁版 Gemini 中「錨定既有 `turnCount` → 注入使用者 Prompt → 點擊送出 → 模型串流思考與輸出 → 回到閒置可輸入狀態」的完整單次生命週期。 |
| **非同步長任務** | `Task` | 由 `gemini_start_task` 建立、在 Go `Task Store` 中追蹤生命週期（`running` \| `awaiting_confirmation` → `completed` \| `failed` \| `aborted`）的長時程工作單元，擁有獨立 `task_id`（UUID），受容量上限（100 筆）與完成後 TTL（2 小時）管控。 |
| **進行中請求** | `Inflight Request` | 已由 Go Hub 發往 Extension 且尚在等待 ACK、完成事件或 `abort` 確認的請求映射（以 `request_id` 關聯 `context.Context` 與結果 channel）。 |
| **共享密鑰** | `Bridge Token` | 存於 `~/.config/gemini-web-bridge/token`（`0600`）與 Chrome `chrome.storage.local` 的 32-byte 隨機密鑰，僅用於 WebSocket 首幀 `auth` 驗證（防 CSWSH）；不接觸或代表任何 Google 帳號 Cookie。 |

## 狀態與操作分類邊界

- **Write Actions（受 `Tab Lock` 互斥保護）**：`gemini_chat`、`gemini_start_task`（底層對應 `chat.send`）。
- **Read-Only Actions（不受 `Tab Lock` 阻擋）**：`gemini_status`、`gemini_get_task`、`gemini_read_conversation`（底層對應 `status.get`、`chat.read` 及純記憶體查詢）。
- **Control Actions**：`auth.verify`、`state.sync`、`chat.abort`、`ping` / `pong`。
