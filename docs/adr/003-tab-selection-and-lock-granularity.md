# ADR-003: 多 Gemini 分頁選取與鎖定粒度策略

- **狀態**：Accepted
- **日期**：2026-12-07

## 背景（Context）
使用者常在 Chrome 中開啟多個 `https://gemini.google.com/*` 分頁，且可能同時開啟多個 `agy` 終端機共用同一個 Go Bridge Daemon。若每次請求都動態抓取「當前焦點分頁」，容易打斷使用者正在手動瀏覽的對話；若一律強制固定全域單鎖，未來則難以讓多個 `agy` 同時跑長任務。此外，當沒有任何 Gemini 分頁時，也需明確界定是否要自動開分頁。

## 決策（Decision）
1. **不自動開分頁**：當 Chrome 中無任何 `https://gemini.google.com/*` 分頁時，一律直接回傳 `NO_GEMINI_TAB` 錯誤，不自動開啟新分頁。
2. **Phase 1–2 採綁定單一 Target Tab + 全域單鎖**：首次選取符合分頁後記錄其 `tab_id`（不搶走系統視窗焦點），並在 `gemini_status` 與 Extension Popup 明確顯示目前綁定分頁，降低初期實作複雜度。
3. **預留 `tab_id` 擴充性**：從第一天起即在相關 MCP Tool Input 與 WebSocket Payload 中保留可選的 `tab_id` 欄位，方便 Phase 3 後續平滑演進為「Per-Tab Lock（多分頁並行）」。

## 影響與權衡（Consequences / Trade-offs）
- **優點**：Phase 1–2 實作簡單且可預期，避免污染使用者手動操作中的其他分頁；無分頁時 Fail-Fast 符合使用者期望。
- **代價**：Phase 1–2 期間多個 `agy` 無法同時對網頁版 Gemini 執行並行寫入（後發者會收到 `TAB_BUSY`），需待有需要時再開啟 Per-Tab Lock。
