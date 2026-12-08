# ADR-004: MV3 Service Worker 保活、斷線喚醒與補注入機制

- **狀態**：Accepted
- **日期**：2026-12-07

## 背景（Context）
Chrome Manifest V3 的 Background Service Worker 在無活躍事件約 30 秒後會被系統終止。若 Go Bridge Daemon 尚未啟動或重啟，純靠記憶體 `setTimeout` 實作的指數退避重連會在 SW 休眠後完全消失；同時，若使用者在安裝或重載 Extension 前就已經開啟了 `gemini.google.com` 分頁，`manifest.json` 宣告的 `content_scripts` 不會自動注入該既有分頁。

## 決策（Decision）
1. **宣告最低瀏覽器版本**：於 `manifest.json` 設定 `"minimum_chrome_version": "116"`，確保支援 Chrome 116+ 的活躍 WebSocket 保活特性，並以 20 秒間隔互傳 JSON `ping`/`pong`。
2. **雙層重連機制**：連線中斷時，前 1–20 秒由記憶體 `setTimeout` 指數退避快速重連（1s/2s/4s/8s/16s），並註冊 `chrome.alarms`（每 0.5–1 分鐘保底觸發）作為 SW 被回收後的定時喚醒機制。
3. **Session 狀態持久化**：進行中的 `target_tab_id`、`request_id`、`task_id` 與斷線期間待回報結果存於 `chrome.storage.session`。
4. **既有分頁冪等補注入**：`background.js` 派發指令前先 ping `content.js`；若無回應，透過 `chrome.scripting.executeScript` 補注入，且 `content.js` 頂部以 `window.__geminiBridgeInjected` 旗標防止重複註冊監聽器。

## 影響與權衡（Consequences / Trade-offs）
- **優點**：即使 Go Daemon 晚於 Chrome 啟動、重啟，或使用者先開了 Gemini 才重載 Extension，皆能無人值守自動復原運作。
- **代價**：`manifest.json` 需額外宣告 `"alarms"`、`"scripting"` 與 `"storage"` 權限，且 SW 啟動流程須納入 storage 讀取與補注入邏輯。
