# 架構決策紀錄索引（Architecture Decision Records）

本目錄收錄 `gemini-web-bridge` 經 `grill-with-docs` 設計審查後拍板的核心架構決策。

| 編號 | 標題 | 狀態 | 日期 |
| :--- | :--- | :--- | :--- |
| [ADR-001](./001-extension-async-messaging.md) | Chrome Extension 長時程任務通訊模型（ACK + Event 串流） | Accepted | 2026-12-07 |
| [ADR-002](./002-cancellation-and-tab-lock-fsm.md) | 請求取消／超時傳播與 Tab Lock 狀態機 | Accepted | 2026-12-07 |
| [ADR-003](./003-tab-selection-and-lock-granularity.md) | 多 Gemini 分頁選取與鎖定粒度策略 | Accepted | 2026-12-07 |
| [ADR-004](./004-mv3-service-worker-keepalive.md) | MV3 Service Worker 保活、斷線喚醒與補注入機制 | Accepted | 2026-12-07 |
| [ADR-005](./005-websocket-origin-and-first-frame-auth.md) | WebSocket 來源防護與 Shared Token 首幀驗證 | Accepted | 2026-12-07 |
| [ADR-006](./006-gemini-dom-injection-and-markdown.md) | Gemini DOM 多行文字注入與 HTML-to-Markdown 保真策略 | Accepted | 2026-12-07 |
| [ADR-007](./007-go-mcp-streamable-http-hardening.md) | Go MCP Streamable HTTP 實例管理、Keepalive 與跨來源防護 | Accepted | 2026-12-07 |
