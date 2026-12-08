---
name: gemini-web-bridge
description: >-
  Use the local gemini-web MCP server (`gemini_status`, `gemini_chat`,
  `gemini_start_task`, `gemini_get_task`, `gemini_read_conversation`) in a
  token-efficient way across host agents (such as agy or Claude Code). Activate
  when offloading deep research, heavy reasoning, broad web synthesis, or
  second opinions to Gemini Web, or when checking/continuing a Gemini Web task.
---

# Gemini Web Bridge Usage Guide

Offload heavy thinking and broad web synthesis to the logged-in Chrome Gemini
tab without bloating the host agent's input/output token budget.

## 1. When to Use / When to Skip

- **Use** for:
  - Long-horizon research (`deep_research`), broad comparisons, or multi-source synthesis.
  - Heavy reasoning (`Neon`, `thinking_level: "high"`), architecture trade-offs, or cross-model second opinions.
  - Explicit user requests to ask or delegate work to Gemini Web.
- **Skip** for:
  - Simple Q&A, quick syntax lookups, or small local code edits where the MCP round-trip and tool result cost more tokens than answering directly.

## 2. Pre-Flight & Tab Lock Etiquette

- Call `gemini_status` first when unsure whether the bridge is connected or idle.
- On `TAB_BUSY`: **do not tight-loop**. Wait or inspect progress with `gemini_status` or `gemini_read_conversation`.
- On `NOT_LOGGED_IN` or `CAPTCHA_REQUIRED`: **stop immediately** and ask the user to log in or solve the challenge in Chrome. Never attempt to automate or bypass auth/CAPTCHA.
- On `EXTENSION_DISCONNECTED` or `NO_GEMINI_TAB`: report the error and ask the user to check the Extension Popup or open `https://gemini.google.com/`.

## 3. Tool & UI Option Selection

| Need | Tool(s) | Recommended Arguments |
| :--- | :--- | :--- |
| Health / lock check | `gemini_status` | `{}` |
| Sync Q&A / review | `gemini_chat` | `new_chat: true`; optional `mode` (`chat` \| `task`), `model` (`Auto` \| `Hydrogen` \| `Neon` \| `Carbon`), `thinking_level` (`low` \| `medium` \| `high`), `tool` (`canvas` \| `google_search` \| `guided_learning` \| etc.) |
| Async long task | `gemini_start_task` -> `gemini_get_task` | `new_chat: true`, `auto_confirm: true`, `mode: "deep_research"` (or `"task"` / `"thinking"` / `"chat"` + `tool`); supports `model` and `thinking_level` |
| Read existing reply | `gemini_read_conversation` | Keep `latest_only: true` unless full multi-turn history is required |

- Note: Gemini Web `task` mode does not expose `Auto`, `thinking_level`, or `+` tools (`deep_research`, `canvas`, etc.); those options automatically target `chat` mode.
- For `gemini_start_task`, either return the `task_id` immediately or wait asynchronously (e.g., via a timer/schedule) instead of polling in a tight loop.

## 4. Token-Saving Rules (Critical)

1. **Request compact output from Gemini**: Ask Gemini for structured bullets, decision tables, or bounded length unless the user explicitly asks for an exhaustive report.
2. **Never reprint long replies verbatim**: When `gemini_chat` or `gemini_get_task` returns a long `reply`, do **not** echo it in full. Output only:
   - A concise executive summary (3–7 bullets) or key findings,
   - Next actions (or apply the code/doc changes directly), and
   - The `conversation_url` so the user can read the full output in Chrome.
3. **Avoid context bloat**:
   - Never re-call `gemini_get_task` on a `task_id` whose `reply` you have already received.
   - Keep `latest_only: true` on `gemini_read_conversation` whenever possible.
   - Prefer `new_chat: true` for independent tasks so prior Gemini threads do not inflate responses.
