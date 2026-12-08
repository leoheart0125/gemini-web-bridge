# ADR-005: WebSocket 來源防護與 Shared Token 首幀驗證

- **狀態**：Accepted
- **日期**：2026-12-07

## 背景（Context）
Localhost WebSocket 必須防範跨站 WebSocket 劫持（CSWSH）與本機未授權存取。然而瀏覽器原生 `new WebSocket(url)` API 無法夾帶自訂 HTTP Header（如 `Authorization`），若把密鑰放進 URL Query（`?token=...`）則容易被寫入伺服器日誌或除錯輸出；此外，Unpacked 開發模式下 Chrome Extension 的 ID 預設會因路徑或重裝而變動，造成 Go 端 Origin 白名單維護困難。

## 決策（Decision）
1. **固定開發期 Extension ID**：在 `extension/manifest.json` 加入開發用固定 `"key"`（Base64 公鑰），永久鎖定 Extension ID，讓 Go 端 `Origin` 白名單穩定對齊 `chrome-extension://<固定ID>`。實作階段須以單元測試驗證 `coder/websocket` `OriginPatterns` 對 `chrome-extension://` scheme 的 host 比對行為。
2. **首幀 `auth` Envelope 認證**：WS URL 維持乾淨的 `ws://127.0.0.1:18765/ws`。連線建立後，Extension 必須在 **3 秒內**送出第一條 `{"type":"auth","action":"auth.verify","payload":{"token":"..."}}` 訊息；Go 端對 `~/.config/gemini-web-bridge/token`（`0600`）以 `subtle.ConstantTimeCompare` 比對，未通過或超時立即關閉連線。

## 影響與權衡（Consequences / Trade-offs）
- **優點**：Shared Token 不會出現在任何 URL 或 HTTP access log 中，同時開發期重新載入 Extension 不會變動 ID。
- **代價**：WS 連線建立後多一個 `unauthenticated -> authenticated` 狀態階段與 3 秒認證超時計時器；需在 `manifest.json` 保留一組本機開發用公鑰。
