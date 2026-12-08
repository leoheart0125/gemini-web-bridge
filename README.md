# gemini-web-bridge

將網頁版 Google Gemini（`https://gemini.google.com/`）封裝為本地 **MCP (Model Context Protocol) Streamable HTTP** 服務的橋接守護行程，讓多個 Antigravity CLI（`agy`）終端機／工作區可安全共用同一個已登入的 Chrome Gemini 分頁，進行多輪對話、模型切換、Extended Thinking 與 Deep Research 長任務，並以純 DOM-to-Markdown Walker 還原乾淨的 Markdown 回覆。

---

## 1. 專案簡介與架構概覽

本專案採用「**單一常駐 Go Bridge Daemon + Chrome Extension (MV3)**」架構，避免 `stdio` 模式在多開 `agy` 視窗時發生 WebSocket port 衝突，同時將所有 Google 帳號登入態保留在使用者日常 Chrome Profile 中（Go 端不抽取也不儲存任何 Google Cookie）。

```text
agy Instance 1 ──┐
                 ├──► http://127.0.0.1:18765/mcp (Streamable HTTP + CrossOriginProtection)
agy Instance 2 ──┘          │
                            ▼
                 Go Bridge Daemon (cmd/bridge)
                 ├── Hub & Tab Lock FSM (IDLE → BUSY → ABORTING → IDLE)
                 ├── Task Store (上限 100 筆已完成任務 / 2 小時 TTL)
                 ├── GET /health
                 └── /ws (Origin 檢查 + 首幀 auth.verify + 45s ReadDeadline)
                            ▲
                            │ ws://127.0.0.1:18765/ws (20s ping/pong + state.sync)
                            ▼
                 Chrome Extension MV3 (extension/background.js + chrome.alarms)
                            │
                            ▼ (ping 探針 + executeScript 補注入 + ACK/事件串流)
                 Content Script (extension/content.js) ◄──► https://gemini.google.com/*
```

### 核心設計重點
- **多實例共用**：所有 `agy` 行程透過 `http://127.0.0.1:18765/mcp` 連線至同一 daemon（設定 `StreamKeepAlive: 15s`、`SessionTimeout: 30m`，且 `http.Server` 不設固定 `WriteTimeout` 以保護 SSE 與 WebSocket 長連線）。
- **安全邊界**：僅監聽 `127.0.0.1:18765`；`/mcp` 外層包覆 `http.NewCrossOriginProtection()`；`/ws` 強制比對 `chrome-extension://edfnmfpemiaopbhjdbdldgbemkojnbmi` Origin，並在連線後 3 秒內透過首幀 `auth.verify` 驗證 32-byte Shared Token（絕不將 Token 放進 URL Query）。
- **人機邊界**：不自動開啟 Gemini 分頁、不自動繞過登入或 CAPTCHA；遇到未登入或人機挑戰時立即回傳 `NOT_LOGGED_IN` / `CAPTCHA_REQUIRED` 由使用者於 Chrome 手動處理。

---

## 2. 環境需求

- **Go（選填）**：若直接下載 GitHub Release 壓縮檔，**不需要安裝 Go**；僅從原始碼編譯才需要 Go `1.27.4`（專案根目錄 `.tool-versions` 已鎖定 `golang 1.27.4` 供 `asdf` 使用）。
- **Google Chrome**：版本 `116` 以上（`extension/manifest.json` 設定 `"minimum_chrome_version": "116"`，以支援 MV3 Service Worker 活躍 WebSocket 保活）。
- **作業系統**：macOS / Linux / Windows（Release 皆提供預編譯執行檔；macOS 另附 `launchd` 一鍵背景常駐腳本）。
- **MCP 用戶端**：Antigravity CLI（`agy`）。

---

## 3. 安裝與建置步驟

### 方式一：從 GitHub Release 安裝（免裝 Go，推薦）

1. 前往本專案的 **GitHub Releases** 頁面，依系統架構下載對應壓縮檔：
   - macOS (Apple Silicon)：`gemini-web-bridge_<version>_darwin_arm64.zip`
   - macOS (Intel)：`gemini-web-bridge_<version>_darwin_amd64.zip`
   - Linux (x86_64)：`gemini-web-bridge_<version>_linux_amd64.zip`
   - Linux (ARM64)：`gemini-web-bridge_<version>_linux_arm64.zip`
   - Windows (x86_64)：`gemini-web-bridge_<version>_windows_amd64.zip`
2. 將壓縮檔解壓縮至 `<解壓縮目錄>`（內含 `bin/`、`extension/`、`mcp_config.example.json`、`README.md`；macOS 版另附 `deploy/`）。
3. **macOS 解除 Gatekeeper quarantine 屬性**（若未執行，系統可能阻擋未簽署的二進位執行檔）：

   ```bash
   cd <解壓縮目錄>
   xattr -dr com.apple.quarantine ./bin/gemini-web-bridge
   ```

4. **啟動或安裝背景服務**：
   - macOS 一鍵安裝 `launchd` 背景常駐服務（腳本內建清除 quarantine 屬性，並自動啟動 `local.gemini-web-bridge`）：
     ```bash
     cd <解壓縮目錄>
     ./deploy/install-launchd.sh
     ```
     若要卸載背景服務：
     ```bash
     ./deploy/uninstall-launchd.sh
     ```
   - 各平台前景手動啟動指令：
     - macOS / Linux：
       ```bash
       cd <解壓縮目錄>
       ./bin/gemini-web-bridge
       ```
     - Windows（PowerShell / CMD）：
       ```powershell
       cd <解壓縮目錄>
       .\bin\gemini-web-bridge.exe
       ```
5. Chrome Extension 請直接載入 `<解壓縮目錄>/extension/`，MCP 設定請參考根目錄的 `mcp_config.example.json`。

---

### 方式二：從原始碼建置

於 `<專案目錄>` 執行（需安裝 Go `1.27.4`）：

```bash
cd <專案目錄>

# 確認 Go 版本為 go1.27.4
go version

# 編譯 binary 至 ./bin/gemini-web-bridge
make build
# 或直接使用 go build：
# go build -o bin/gemini-web-bridge ./cmd/bridge

# 執行靜態檢查與完整測試（含 race detector）
make lint
make test
```

若要直接不產生檔案暫時啟動測試，也可使用：

```bash
make run
```

---

## 4. 啟用方式（Step-by-step）

### 步驟 1：啟動 Go Bridge Daemon

可選擇**手動啟動**或安裝為 **macOS `launchd` 背景常駐服務**：

#### 方式 A：手動執行（前景開發／除錯）

```bash
cd <解壓縮目錄或專案目錄>
./bin/gemini-web-bridge
```

（Windows 請執行 `.\bin\gemini-web-bridge.exe`）

#### 方式 B：安裝為 macOS `launchd` 開機常駐服務

執行 `./deploy/install-launchd.sh`（或從原始碼目錄執行 `make install-launchd`），腳本會清除 quarantine 屬性、將 `bin/gemini-web-bridge` 複製到 `~/.local/bin/gemini-web-bridge`，並將 `deploy/local.gemini-web-bridge.plist` 部署至 `~/Library/LaunchAgents/local.gemini-web-bridge.plist` 後以 `launchctl bootstrap` 啟動（標準輸出／錯誤日誌位於 `~/.config/gemini-web-bridge/bridge.stdout.log` 與 `bridge.stderr.log`）：

```bash
cd <解壓縮目錄或專案目錄>
./deploy/install-launchd.sh
# 若在原始碼目錄也可使用：make install-launchd
```

若日後需停用並移除：

```bash
./deploy/uninstall-launchd.sh
# 若在原始碼目錄也可使用：make uninstall-launchd
```

> **Token 自動建立**：首次啟動時若 `~/.config/gemini-web-bridge/token` 不存在，daemon 會使用 `crypto/rand` 自動產生 32 bytes 隨機 hex token，並以 `0600` 權限寫入該檔案。查看 Token 供下一步貼入 Extension：
> ```bash
> cat ~/.config/gemini-web-bridge/token
> ```

---

### 步驟 2：載入並設定 Chrome Extension

1. 在 Chrome 開啟 `chrome://extensions/`。
2. 開啟右上角的「**開發人員模式**（Developer mode）」。
3. 點擊「**載入未封裝項目**（Load unpacked）」，選擇 `<解壓縮目錄或專案目錄>/extension` 目錄。
4. 確認 Extension 卡片顯示的 **ID** 為固定值：
   `edfnmfpemiaopbhjdbdldgbemkojnbmi`
   （由 `extension/manifest.json` 內的固定 `"key"` 鎖定，確保與 Go Bridge 預設允許的 Origin 一致）。
5. 點擊 Chrome 工具列上的 **Gemini Web Bridge** 圖示開啟 Popup：
   - **Go Bridge Server URL**：確認為 `ws://127.0.0.1:18765/ws`（預設值）。
   - **Shared Token (~/.config/gemini-web-bridge/token)**：貼上步驟 1 產生的 Token。
   - 點擊 **Save & Reconnect**（或直接點擊 **Reconnect**，Popup 亦會先儲存目前輸入值再觸發重連）。
6. 觀察 Popup 狀態列：**WebSocket** 燈號應轉為綠燈並顯示 `Connected`，**Extension ID** 顯示 `edfnmfpemiaopbhjdbdldgbemkojnbmi`。

---

### 步驟 3：在 Chrome 開啟並登入 Gemini

1. 在同一份 Chrome Profile 中開啟 `https://gemini.google.com/` 並完成 Google 帳號登入。
2. Extension **不會**自動開啟新分頁，也**不會**搶走視窗焦點；首次找到符合 `https://gemini.google.com/*` 的分頁後即會綁定為 `Target Tab`。
3. 再次打開 Extension Popup，確認 **Target Tab** 顯示分頁編號（例如 `#123`），**Tab Lock** 顯示 `IDLE`。也可點擊 **Test Status** 按鈕檢查 `logged_in: true`。

---

### 步驟 4：設定 `agy` 並驗證連線

1. 參考 `mcp_config.example.json`（原始碼目錄位於 `deploy/mcp_config.example.json`），將 `gemini-web` 加入 `~/.gemini/config/mcp_config.json`：

   ```json
   {
     "mcpServers": {
       "gemini-web": {
         "url": "http://127.0.0.1:18765/mcp"
       }
     }
   }
   ```

2. 先用 `curl` 檢查本地健康端點：

   ```bash
   curl -s http://127.0.0.1:18765/health
   ```

   預期看到類似輸出（`extension_connected` 必須為 `true`）：

   ```json
   {"extension_connected":true,"lock_state":"IDLE","status":"ok","uptime_sec":12}
   ```

3. 在 `agy` 中呼叫 `gemini_status` 工具，確認回傳 `connected: true`、`logged_in: true` 且 `lock_state: "IDLE"`，即完成啟用。

---

## 5. 可用 MCP 工具列表

所有工具皆透過 `http://127.0.0.1:18765/mcp` 暴露，並於輸入預留可選的 `tab_id`（Phase 1–2 預設綁定單一 Target Tab 並採全域 `Tab Lock`）：

| 工具名稱 | 操作類型 | 參數（Input） | 回傳重點（Output）與說明 |
| :--- | :--- | :--- | :--- |
| `gemini_status` | 唯讀 | `tab_id` (int, optional) | 回傳 `connected`、`extension_version`、`target_tab_id`、`logged_in`、`lock_state`（`IDLE` \| `BUSY` \| `ABORTING`）、`busy`、`current_url`。不受鎖阻擋。 |
| `gemini_chat` | 寫入（需鎖） | `prompt` (string, required)<br>`new_chat` (bool, optional, default `false`)<br>`model` (string, optional)<br>`mode` (string, optional: `chat` \| `task`)<br>`thinking_level` (string, optional: `low` \| `medium` \| `high`)<br>`tool` (string, optional: `deep_research` \| `canvas` \| `google_search` \| `guided_learning` \| `create_image` \| `create_video` \| `create_music`)<br>`timeout_sec` (int, optional, default `120`)<br>`tab_id` (int, optional) | 同步等待回覆並透過 MCP `notifications/progress` 推播進度；支援新版頂層 `對話`/`任務` 切換、模型關鍵字（`Auto`、`Hydrogen`、`Neon`、`Carbon`、`Flash`、`Pro`）、`思考程度` 調整及 `+`／`更多工具` 子選單啟用，找不到項目會 Fail-Fast 回傳 `MODEL_NOT_FOUND`。回傳 `reply`（Markdown）、`conversation_url`、`duration_ms`。 |
| `gemini_start_task` | 寫入（需鎖） | `prompt` (string, required)<br>`mode` (string, optional: `deep_research` \| `task` \| `thinking` \| `chat` \| `default`)<br>`model` (string, optional)<br>`thinking_level` (string, optional: `low` \| `medium` \| `high`)<br>`tool` (string, optional)<br>`new_chat` (bool, optional, default `true`)<br>`auto_confirm` (bool, optional, default `true`)<br>`tab_id` (int, optional) | 針對 Deep Research、Gemini `任務` 模式或 Extended Thinking 長任務立即回傳 `task_id`（UUID）與 `status: "running"`。`auto_confirm: true` 時遇到研究計畫 `Start research` 按鈕會自動點擊繼續；`false` 時進入 `awaiting_confirmation`。 |
| `gemini_get_task` | 唯讀 | `task_id` (string, required) | 輪詢長任務狀態：`running` \| `awaiting_confirmation` \| `completed` \| `failed` \| `aborted`，附帶 `progress_hint`、`reply`、`conversation_url`、`error`。已完成／失敗任務最多保留 100 筆、TTL 2 小時，逾期或不存在回傳 `TASK_NOT_FOUND`。 |
| `gemini_read_conversation` | 唯讀 | `latest_only` (bool, optional, default `true`)<br>`tab_id` (int, optional) | 讀取目前 Target Tab 最新回覆或整段可見對話（`messages: [{role, content}]`、`conversation_url`、`tab_id`）。不受 `Tab Lock` 阻擋。 |

---

## 6. 設定參數與環境變數

Go Bridge Daemon（`internal/config/config.go`）支援透過環境變數或 CLI flag 覆寫設定（CLI flag 優先權高於環境變數）：

| CLI Flag | 環境變數 | 預設值 | 說明 |
| :--- | :--- | :--- | :--- |
| `-addr` | `BRIDGE_ADDR` | `127.0.0.1:18765` | HTTP / MCP / WebSocket 監聽位址（建議維持 loopback 位址，勿綁定 `0.0.0.0`） |
| `-token-file` | `BRIDGE_TOKEN_FILE` | `~/.config/gemini-web-bridge/token` | Shared Token 檔案路徑；不存在時自動產生 32-byte 隨機 hex token（權限 `0600`） |
| `-extension-ids` | `BRIDGE_EXTENSION_IDS` | `edfnmfpemiaopbhjdbdldgbemkojnbmi` | 允許連線的 Chrome Extension ID 逗號分隔清單（會自動轉為 `chrome-extension://<id>` `OriginPatterns`） |

Chrome Extension 設定則儲存於 `chrome.storage.local`（透過 Popup 介面修改）：
- `serverUrl`：預設 `ws://127.0.0.1:18765/ws`（會自動剝除任何 query string 與認證欄位）
- `sharedToken`：對應 `~/.config/gemini-web-bridge/token` 內容

---

## 7. 常見問題與排錯

### `EXTENSION_DISCONNECTED`
- **原因**：Go Daemon 尚未與 Chrome Extension 建立通過認證的 WebSocket 連線。
- **排查方式**：
  1. 確認 daemon 正在執行：`curl -s http://127.0.0.1:18765/health`。
  2. 開啟 Extension Popup 確認 **WebSocket** 狀態：若顯示 `Token Required` 或 `Auth Error`，請重新比對 `~/.config/gemini-web-bridge/token` 與 Popup 欄位是否完全一致（前後無多餘空白），點擊 **Save & Reconnect** 或 **Reconnect**。
  3. 若在 `chrome://extensions/` 剛重新載入 Extension，可點擊 Popup 的 **Reconnect** 或等待 `chrome.alarms`（每 0.5 分鐘）自動喚醒重連。
  4. 若自訂了 Extension（變更了 `manifest.json` 的 `key`），請將新的 Extension ID 透過 `BRIDGE_EXTENSION_IDS` 或 `-extension-ids` 加入白名單。

### `NO_GEMINI_TAB`
- **原因**：Chrome 中沒有任何符合 `https://gemini.google.com/*` 的分頁（依設計決策，系統不會自動開啟新分頁）。
- **排查方式**：手動在 Chrome 開啟 `https://gemini.google.com/` 並登入；若分頁在載入 Extension 前就已開啟，下一次呼叫指令時 `background.js` 會先送 `bridge.ping`，偵測無回應後自動透過 `chrome.scripting.executeScript` 補注入 `content.js`。

### `TAB_BUSY`
- **原因**：目前 Target Tab 正在生成回覆（`BUSY`）或正在中止上一個請求（`ABORTING`）。
- **排查方式**：
  - 呼叫 `gemini_status` 查看目前 `lock_state`，或用 `gemini_read_conversation` 唯讀查看進度。
  - 若在 `agy` 按 `Ctrl+C` 中斷了長時間生成，Go Hub 會自動轉為 `ABORTING` 並對瀏覽器發送 `chat.abort` 點擊停止鈕，待頁面恢復閒置後才會解鎖回 `IDLE`（若 WS 斷線，最多等待寬限期後自動復原）。

### `NOT_LOGGED_IN` / `CAPTCHA_REQUIRED`
- **原因**：Google 帳號登入過期，或 Gemini 網頁觸發反機器人／人機挑戰。
- **排查方式**：系統會立即中止任務且絕不繞過驗證。請直接切換到 Chrome 的 Gemini 分頁手動重新登入或完成驗證後，再重新呼叫 `agy` 工具。

### 多視窗與多 Chrome Profile 注意事項
- **多個 `agy` 終端機／工作區**：所有 `agy` 實例皆可同時連線至 `http://127.0.0.1:18765/mcp` 並平行執行唯讀查詢（`gemini_status`、`gemini_get_task`、`gemini_read_conversation`）；寫入操作（`gemini_chat`、`gemini_start_task`）由 `Tab Lock` 互斥排程。
- **多個 Chrome Profile**：僅建議在**單一**主要使用的 Chrome Profile 啟用本 Extension。若同時在兩個 Chrome Profile 安裝並連線至同一個 `127.0.0.1:18765`，後連入的連線會因單一活躍連線設計（遞增 `conn_id`）取代前者，導致連線互相搶占。

---

## 8. 相關文件連結

- [統一語言詞彙表 (`docs/glossary.md`)](docs/glossary.md)
- [架構決策紀錄索引 (`docs/adr/README.md`)](docs/adr/README.md)
  - [ADR-001：Chrome Extension 長時程任務通訊模型](docs/adr/001-extension-async-messaging.md)
  - [ADR-002：請求取消／超時傳播與 Tab Lock 狀態機](docs/adr/002-cancellation-and-tab-lock-fsm.md)
  - [ADR-003：多 Gemini 分頁選取與鎖定粒度策略](docs/adr/003-tab-selection-and-lock-granularity.md)
  - [ADR-004：MV3 Service Worker 保活、斷線喚醒與補注入機制](docs/adr/004-mv3-service-worker-keepalive.md)
  - [ADR-005：WebSocket 來源防護與 Shared Token 首幀驗證](docs/adr/005-websocket-origin-and-first-frame-auth.md)
  - [ADR-006：Gemini DOM 多行文字注入與 HTML-to-Markdown 保真策略](docs/adr/006-gemini-dom-injection-and-markdown.md)
  - [ADR-007：Go MCP Streamable HTTP 實例管理、Keepalive 與跨來源防護](docs/adr/007-go-mcp-streamable-http-hardening.md)
