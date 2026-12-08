# ADR-007: Go MCP Streamable HTTP 實例管理、Keepalive 與跨來源防護

- **狀態**：Accepted
- **日期**：2026-12-07

## 背景（Context）
多位 `agy` 終端機用戶端透過 Streamable HTTP 共用同一個常駐 Go Bridge Daemon。若照舊規格設定已棄用的 `StreamableHTTPOptions.CrossOriginProtection` 欄位、在 `http.Server` 加上固定 `WriteTimeout`，或未設定 SSE Keepalive 與 Session 回收，會導致編譯警告／行為不符、長對話 SSE 半途被 Go Server 強制斷開，以及 `agy` 非正常關閉後留下孤兒 Session。

## 決策（Decision）
1. **跨來源防護更新**：棄用 `StreamableHTTPOptions.CrossOriginProtection`，改於 `/mcp` handler 外層包覆 Go 標準庫 `http.NewCrossOriginProtection()` middleware，並維持 `StreamableHTTPOptions.DisableLocalhostProtection` 為 `false`。
2. **長連線保活與 Session 回收**：設定 `StreamKeepAlive: 15 * time.Second` 與 `SessionTimeout: 30 * time.Minute`，並於 `http.Server` **禁止設定固定 `WriteTimeout`**，改由各 MCP tool call 的 `context.Context` 控制逾時上限。
3. **信任邊界明文化**：明確宣告僅綁定 `127.0.0.1` 的 `/mcp` 端點信任同一 macOS 使用者帳號下執行的本機 CLI 行程（無額外 Bearer Token）。

## 影響與權衡（Consequences / Trade-offs）
- **優點**：對齊最新 `modelcontextprotocol/go-sdk` 規範，保障數分鐘長對話與 15 分鐘內非同步輪詢穩定不斷線，並自動回收孤兒 MCP Session。
- **代價**：同一台機器上同使用者的其他本機進程理論上可存取 `http://127.0.0.1:18765/mcp`（單人開發機可接受之風險；若未來需多租戶隔離可再外加 Bearer Token middleware）。
