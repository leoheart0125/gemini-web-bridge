# ADR-002: 請求取消／超時傳播與 Tab Lock 狀態機

- **狀態**：Accepted
- **日期**：2026-12-07

## 背景（Context）
當 `agy` 使用者按下 `Ctrl+C` 取消 MCP 呼叫（`ctx.Done()`），或 `gemini_chat` 超過 `timeout_sec`（回傳 `GENERATION_TIMEOUT`）時，若 Go 端僅單方面釋放鎖，瀏覽器分頁內的 Gemini 仍在繼續串流生成，下一個請求立即進入便會撞車；若一直不釋放鎖，又會造成 `TAB_BUSY` 長期卡死。此外，WebSocket 若在生成中途斷線重連，雙端狀態也可能出現分裂。

## 決策（Decision）
1. **引入四態 Tab Lock 狀態機**：`IDLE → BUSY → ABORTING → IDLE`。
2. **下發取消指令**：當 `ctx.Done()` 或 `timeout_sec` 觸發時，Go Hub 將鎖由 `BUSY` 轉為 `ABORTING`，把原 `request_id` 標記為已中止（丟棄遲到的完成事件），並立即下發 `chat.abort` 至 Extension。
3. **停止確認後才解鎖**：`content.js` 點擊「停止生成」按鈕並確認頁面回到閒置後回報確認，Go Hub 才將鎖轉回 `IDLE`。
4. **斷線重連對帳（`state.sync`）**：每次 WS 重連完成認證後，Extension 主動送出 `state.sync` 回報目前 Target Tab 是否仍在生成中及暫存結果，由 Go Hub 對齊鎖狀態與 `Task Store`；同時為每次 WS 連線指派遞增 `conn_id`，防止舊連線清理誤殺新連線。

## 影響與權衡（Consequences / Trade-offs）
- **優點**：消除「孤兒生成」與永久 `TAB_BUSY` 死鎖，並確保 WS 斷線重連後雙端狀態一致。
- **代價**：必須設計清晰的狀態轉換與寬限超時保護，防止瀏覽器端在 `ABORTING` 階段卡住時鎖永遠無法釋放。
