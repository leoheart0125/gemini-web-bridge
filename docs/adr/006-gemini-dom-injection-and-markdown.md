# ADR-006: Gemini DOM 多行文字注入與 HTML-to-Markdown 保真策略

- **狀態**：Accepted
- **日期**：2026-12-07

## 背景（Context）
Gemini 網頁版採用 Angular 與類 Quill 富文本編輯器，並啟用嚴格的 Trusted Types / CSP（禁止 `innerHTML`）。實務上有三個高風險 DOM 問題：
1. `document.execCommand('insertText')` 已屬廢棄 API，且面對含 `\n` 的多行 Prompt 時容易被編輯器解讀為按下 Enter 提前送出，或導致換行遺失。
2. 直接修改 `textContent` 清空草稿會破壞編輯器內部狀態，導致送出按鈕無法啟用。
3. 回覆內容直接讀取 `innerText` 會混入 `"Copy code"`、`"Show thinking"` 等 UI 按鈕文字，且完全破壞程式碼圍欄、表格與超連結格式；此外，送出前若未錨定輪數，容易在停止按鈕出現前的空窗期誤抓上一輪回覆，而 Deep Research 則有先出研究計畫等待確認的兩階段特性。

## 決策（Decision）
1. **文字清空與注入**：清空草稿使用全選 + 刪除指令；多行注入優先派發純文字 `ClipboardEvent('paste')`（寫入 `DataTransfer`），失敗時 fallback 至「逐行 `insertText` + `Shift+Enter` 換行」，再派發 `InputEvent('input')` 同步前端狀態。
2. **輪數錨定與完成偵測**：送出前先記錄既有 `turnCount`，僅監聽新增的最後一個 Model Turn 節點；結合「停止按鈕消失 + 新操作列出現 + 1.5s debounce」判斷一般生成結束。若偵測到 Deep Research 的「Start research」確認按鈕，依 `auto_confirm`（預設 `true`）自動點擊或回報 `awaiting_confirmation`。
3. **純 DOM-to-Markdown Walker**：撰寫專用的遞迴 DOM 遍歷器，過濾 UI 控制按鈕與 Thinking 折疊元件，精準還原標題、清單、GFM 表格、連結與帶語言標籤的程式碼圍欄（```` ```lang ````），絕不使用 `innerText`。

## 影響與權衡（Consequences / Trade-offs）
- **優點**：支援多行程式碼 Prompt 與高品質 Markdown 回覆輸出，顯著降低誤判上一輪舊回覆與 Deep Research 假完成的機率。
- **代價**：`content.js` 的 DOM Walker 與集中式 `SELECTORS` 需隨 Gemini 前端重大改版進行維護。
