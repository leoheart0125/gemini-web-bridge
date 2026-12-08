(() => {
  "use strict";

  if (window.__geminiBridgeInjected) return;
  window.__geminiBridgeInjected = true;

  const SELECTORS = {
    inputBox: [
      'rich-textarea div[contenteditable="true"][role="textbox"]',
      'div.ql-editor[contenteditable="true"][role="textbox"]',
      'div[contenteditable="true"][role="textbox"]',
      'textarea[aria-label*="prompt" i]',
      'textarea[aria-label*="Gemini" i]'
    ],
    sendButton: [
      'button:has(mat-icon[fonticon="arrow_upward"])',
      'button:has(mat-icon[data-mat-icon-name="arrow_upward"])',
      'button[data-test-id="send-button"]',
      'button.send-button',
      'button[aria-label*="Send message" i]',
      'button[aria-label*="傳送" i]',
      'button[aria-label*="發送" i]',
      'button[aria-label*="Send" i]:not([aria-label*="feedback" i])'
    ],
    stopButton: [
      'button:has(mat-icon[fonticon="stop"])',
      'button:has(mat-icon[data-mat-icon-name="stop"])',
      'button[data-test-id="stop-button"]',
      'button.stop-button',
      'button[aria-label*="Stop generating" i]',
      'button[aria-label*="Stop response" i]',
      'button[aria-label*="停止生成" i]',
      'button[aria-label*="停止" i]'
    ],
    newChatButton: [
      'a[data-test-id="side-nav-sparkle-button"]',
      '[data-test-id="new-chat-button"]',
      'button[aria-label*="New chat" i]',
      'a[aria-label*="New chat" i]',
      'button[aria-label*="新對話" i]',
      'a[aria-label*="新對話" i]',
      'button[aria-label*="發起新對話" i]'
    ],
    modelPickerTrigger: [
      'button[data-test-id="bard-mode-menu-button"]',
      '[data-test-id="bard-mode-menu-button"] button',
      'bard-mode-switcher button',
      'button[aria-label*="mode picker" i]',
      'button[aria-label*="模式挑選器"]',
      'button[aria-label*="Switch model" i]',
      'button[aria-label*="切換模型" i]',
      'button[aria-label*="model" i]',
      'button[aria-label*="模式" i]'
    ],
    modelMenuItems: [
      'gem-menu-item[role="menuitemradio"]',
      'gem-menu-item[role="menuitemcheckbox"]',
      'gem-menu-item[role="menuitem"]',
      '[role="menuitemcheckbox"]',
      '[role="menuitem"]',
      '[role="menuitemradio"]',
      '[role="option"]',
      'mat-option',
      'button.bard-mode-list-button',
      '.cdk-overlay-pane button'
    ],
    toolsMenuTrigger: [
      'button[aria-haspopup="menu"]:has(mat-icon[fonticon="plus"])',
      'button[aria-haspopup="menu"]:has(mat-icon[data-mat-icon-name="plus"])',
      'toolbox-drawer button',
      'button[aria-label*="Upload and tools" i]',
      'button[aria-label*="上傳與工具"]',
      'button[aria-label*="Tools" i]',
      'button[aria-label*="工具" i]'
    ],
    topModeButtons: [
      'chat-spark-toggle gem-segmented-button button',
      'gem-segmented-button-row gem-segmented-button button'
    ],
    thinkingLevelTrigger: [
      'gem-menu[data-visible="true"] gem-menu-item[role="menuitem"][aria-haspopup="true"]',
      'gem-menu-item[role="menuitem"][aria-haspopup="true"]',
      'gem-menu-item.expandable'
    ],
    thinkingLevelItems: [
      '.expand-content gem-menu-item[role="menuitemradio"]',
      '.expand-content [role="menuitemradio"]'
    ],
    activeToolChips: [
      'toolbox-drawer gem-attachment',
      'gem-attachment[type="chip"]'
    ],
    modelTurn: [
      'model-response',
      '[data-message-author-role="model"]',
      'message-content.model-response-text'
    ],
    userTurn: [
      'user-query',
      '[data-message-author-role="user"]'
    ],
    allTurns: 'user-query, model-response, [data-message-author-role="user"], [data-message-author-role="model"]',
    modelContentRoot: [
      '.markdown.markdown-main-panel',
      '.markdown',
      'message-content',
      '.model-response-text'
    ],
    actionBar: [
      '.response-footer',
      'message-actions',
      '[data-test-id="message-actions"]',
      'button[aria-label*="Copy" i]',
      'button[aria-label*="複製" i]',
      'button[aria-label*="Good response" i]',
      'button[aria-label*="喜歡" i]'
    ],
    startResearchButton: [
      'button[data-test-id="confirm-research-plan-button"]',
      'button[aria-label*="Start research" i]',
      'button[aria-label*="開始研究" i]'
    ],
    thinkingIndicator: [
      'model-thoughts',
      '.thoughts-container',
      '[data-test-id="thoughts-container"]',
      'button[aria-label*="Show thinking" i]',
      'button[aria-label*="顯示思考過程" i]'
    ],
    loginPrompt: [
      'a[href*="accounts.google.com/ServiceLogin"]',
      'a[href*="accounts.google.com/v3/signin"]',
      'button[aria-label*="Sign in" i]',
      'a[aria-label*="Sign in" i]',
      'button[aria-label*="登入" i]',
      'a[aria-label*="登入" i]'
    ],
    captchaChallenge: [
      'iframe[src*="recaptcha"]',
      'iframe[src*="accounts.google.com/challenge"]',
      '#captcha-form',
      '.g-recaptcha',
      '[data-sitekey]'
    ],
    noiseSelector: [
      'button',
      '[role="button"]',
      '.code-block-decoration',
      '.header-formatted',
      '.table-footer',
      '.export-sheets-button',
      'model-thoughts',
      '.thoughts-container',
      '.thoughts-header',
      '.thinking-header',
      '.response-footer',
      'message-actions',
      '[data-test-id="message-actions"]',
      '.sr-only',
      '.cdk-visually-hidden',
      '[aria-hidden="true"]',
      'svg',
      'mat-icon'
    ].join(", ")
  };

  const MODEL_KEYWORD_MAP = [
    { canonical: "auto", modeIds: ["8c46e95b1a07cecc"], keywords: ["auto", "自動"] },
    { canonical: "hydrogen", modeIds: ["56fdd199312815e2"], keywords: ["hydrogen", "4 hydrogen", "全天候貼心協助"] },
    { canonical: "neon", modeIds: ["e6fa609c3fa255c0"], keywords: ["neon", "4 neon", "深入分析"] },
    { canonical: "carbon", modeIds: ["upsell_MODE_CATEGORY_ULTRA"], keywords: ["carbon", "4 carbon", "程式編寫與複雜任務"] },
    { canonical: "flash", modeIds: [], keywords: ["flash", "快速", "2.0 flash", "2.5 flash", "3.0 flash"] },
    { canonical: "pro", modeIds: [], keywords: ["pro", "進階", "2.5 pro", "1.5 pro"] },
    { canonical: "thinking", modeIds: [], keywords: ["thinking", "思考型", "思考", "reasoning", "推理"] },
    { canonical: "deep_research", modeIds: [], keywords: ["deep research", "深度研究"] }
  ];

  const TOP_MODE_MAP = {
    chat: ["chat", "對話"],
    task: ["task", "tasks", "任務"]
  };

  const THINKING_LEVEL_MAP = {
    low: ["low", "低", "快速高效"],
    medium: ["medium", "med", "中", "中等", "適中"],
    high: ["high", "高", "詳盡"]
  };

  const TOOL_MAP = {
    deep_research: {
      fonticons: ["deep_research"],
      keywords: ["deep research", "深度研究"]
    },
    guided_learning: {
      fonticons: ["guided_learning"],
      keywords: ["guided learning", "引導式學習"]
    },
    canvas: {
      fonticons: ["canvas"],
      keywords: ["canvas"]
    },
    google_search: {
      fonticons: ["search", "google"],
      keywords: ["搜尋 google", "google search", "search google"]
    },
    create_image: {
      fonticons: ["image_create", "image", "palette"],
      keywords: ["建立圖像", "create image", "generate image"]
    },
    create_video: {
      fonticons: ["movie", "videocam"],
      keywords: ["建立影片", "create video", "generate video"]
    },
    create_music: {
      fonticons: ["music", "music_note", "audio_spark"],
      keywords: ["創作音樂", "create music"]
    }
  };

  const TEXT_DEBOUNCE_MS = 1500;
  const PROGRESS_THROTTLE_MS = 3000;

  let activeTask = null;

  function sleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms));
  }

  function isElementVisible(el) {
    if (!el || !el.isConnected) {
      return false;
    }
    const style = window.getComputedStyle(el);
    if (style.display === "none" || style.visibility === "hidden" || style.opacity === "0") {
      return false;
    }
    const rect = el.getBoundingClientRect();
    return rect.width > 0 || rect.height > 0;
  }

  function queryFirstVisible(selectors, root = document) {
    const list = Array.isArray(selectors) ? selectors : [selectors];
    for (const sel of list) {
      const nodes = root.querySelectorAll(sel);
      for (const node of nodes) {
        if (isElementVisible(node)) {
          return node;
        }
      }
    }
    return null;
  }

  function queryAllCombined(selectors, root = document) {
    const list = Array.isArray(selectors) ? selectors : [selectors];
    const seen = new Set();
    const results = [];
    for (const sel of list) {
      const nodes = root.querySelectorAll(sel);
      for (const node of nodes) {
        if (!seen.has(node)) {
          seen.add(node);
          results.push(node);
        }
      }
    }
    return results;
  }

  function detectAuthOrCaptchaError() {
    if (
      window.location.hostname === "accounts.google.com" ||
      window.location.pathname.includes("/signin")
    ) {
      return {
        code: "NOT_LOGGED_IN",
        message: "Redirected to Google sign-in page. Please log in manually in Chrome."
      };
    }

    const captchaEl = queryFirstVisible(SELECTORS.captchaChallenge);
    if (captchaEl) {
      return {
        code: "CAPTCHA_REQUIRED",
        message: "CAPTCHA or human verification challenge detected on Gemini page."
      };
    }

    const inputEl = queryFirstVisible(SELECTORS.inputBox);
    const loginEl = queryFirstVisible(SELECTORS.loginPrompt);
    if (loginEl && !inputEl) {
      return {
        code: "NOT_LOGGED_IN",
        message: "Gemini page is not signed in. Please sign in manually in Chrome."
      };
    }

    // Even if input is hidden or sign-in button text explicitly says Sign in / 登入 without avatar
    if (!inputEl) {
      const buttons = document.querySelectorAll("a, button");
      for (const btn of buttons) {
        if (!isElementVisible(btn)) continue;
        const label = (btn.textContent || "").trim().toLowerCase();
        if (label === "sign in" || label === "登入") {
          return {
            code: "NOT_LOGGED_IN",
            message: "Gemini page shows Sign in prompt. Please sign in manually in Chrome."
          };
        }
      }
    }

    return null;
  }

  function getModelTurns() {
    return queryAllCombined(SELECTORS.modelTurn);
  }

  function isStopButtonVisible() {
    return Boolean(queryFirstVisible(SELECTORS.stopButton));
  }

  function findStartResearchButton(scopeRoot = document) {
    const direct = queryFirstVisible(SELECTORS.startResearchButton, scopeRoot);
    if (direct) {
      return direct;
    }
    const buttons = scopeRoot.querySelectorAll("button");
    for (const btn of buttons) {
      if (!isElementVisible(btn)) continue;
      const text = (btn.textContent || "").trim().toLowerCase();
      if (text === "start research" || text === "開始研究") {
        return btn;
      }
    }
    return null;
  }

  function hasActionBar(turnNode) {
    if (!turnNode || !turnNode.isConnected) {
      return false;
    }
    if (queryFirstVisible(SELECTORS.actionBar, turnNode)) {
      return true;
    }
    // Some Gemini versions place action buttons in a sibling wrapper right below model-response.
    const parent = turnNode.parentElement;
    if (parent && queryFirstVisible(SELECTORS.actionBar, parent)) {
      return true;
    }
    return false;
  }

  function expandKeywordsForQuery(requested) {
    const norm = requested.trim().toLowerCase();
    const keywords = new Set([norm]);
    for (const entry of MODEL_KEYWORD_MAP) {
      if (
        entry.canonical === norm ||
        entry.keywords.some((kw) => norm.includes(kw) || kw.includes(norm))
      ) {
        for (const kw of entry.keywords) {
          keywords.add(kw);
        }
      }
    }
    return Array.from(keywords);
  }

  function matchesModelKeywords(candidateText, keywords) {
    const norm = (candidateText || "").trim().toLowerCase();
    if (!norm) return false;
    return keywords.some((kw) => norm.includes(kw));
  }

  function normalizeOptionKey(raw) {
    return (typeof raw === "string" ? raw : "")
      .trim()
      .toLowerCase()
      .replace(/[\s-]+/g, "_");
  }

  function resolveCanonicalModel(requested) {
    const norm = (requested || "").trim().toLowerCase();
    for (const entry of MODEL_KEYWORD_MAP) {
      if (
        entry.canonical === norm ||
        entry.keywords.some((kw) => norm.includes(kw) || kw.includes(norm))
      ) {
        return entry.canonical;
      }
    }
    return norm;
  }

  function resolveThinkingLevelKey(raw) {
    const norm = normalizeOptionKey(raw);
    if (!norm) return "";
    for (const [key, keywords] of Object.entries(THINKING_LEVEL_MAP)) {
      if (key === norm || keywords.some((kw) => norm === kw || norm.includes(kw))) {
        return key;
      }
    }
    return norm;
  }

  function resolveToolSpec(raw) {
    const key = normalizeOptionKey(raw);
    if (!key) return null;
    if (TOOL_MAP[key]) {
      return { key, ...TOOL_MAP[key] };
    }
    for (const [mapKey, spec] of Object.entries(TOOL_MAP)) {
      if (spec.keywords.some((kw) => key === normalizeOptionKey(kw) || key.includes(normalizeOptionKey(kw)))) {
        return { key: mapKey, ...spec };
      }
    }
    const rawLower = raw.trim().toLowerCase();
    return { key, fonticons: [key], keywords: [rawLower] };
  }

  function isModelMenuOpen() {
    return queryAllCombined([
      'gem-menu[data-visible="true"] gem-menu-item[role="menuitemradio"]',
      'gem-menu-item[role="menuitemradio"]',
      '.cdk-overlay-pane [role="menuitemradio"]'
    ]).some(isElementVisible);
  }

  async function closeMenuIfOpen(triggerBtn) {
    const open =
      queryFirstVisible('gem-menu[data-visible="true"]') ||
      isModelMenuOpen();
    if (!open) {
      return;
    }
    if (triggerBtn && isElementVisible(triggerBtn)) {
      triggerBtn.click();
      await sleep(150);
    }
    if (queryFirstVisible('gem-menu[data-visible="true"]') || isModelMenuOpen()) {
      document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true }));
      await sleep(100);
    }
  }

  function elementMatchesTool(el, toolSpec) {
    if (!el) return false;
    const iconEl = el.querySelector("mat-icon[fonticon], mat-icon[data-mat-icon-name]");
    if (iconEl && toolSpec.fonticons && toolSpec.fonticons.length > 0) {
      const fi = (iconEl.getAttribute("fonticon") || iconEl.getAttribute("data-mat-icon-name") || "").trim().toLowerCase();
      if (fi && toolSpec.fonticons.includes(fi)) {
        return true;
      }
    }
    const candidate = `${el.textContent || ""} ${el.getAttribute("aria-label") || ""}`;
    return matchesModelKeywords(candidate, toolSpec.keywords);
  }

  async function selectTopModeIfNeeded(targetTopMode, explicitTaskRequested) {
    if (!targetTopMode) {
      return null;
    }
    const keywords = TOP_MODE_MAP[targetTopMode];
    if (!keywords) {
      return null;
    }
    const buttons = queryAllCombined(SELECTORS.topModeButtons).filter(isElementVisible);
    const matched = buttons.find((btn) => matchesModelKeywords(btn.textContent, keywords));
    if (!matched) {
      if (explicitTaskRequested) {
        return {
          code: "MODEL_NOT_FOUND",
          message: `Requested mode "${targetTopMode}" was not found in Gemini UI.`
        };
      }
      return null;
    }
    const segParent = matched.closest("gem-segmented-button");
    const alreadySelected =
      (segParent && segParent.classList.contains("gem-segmented-button-selected")) ||
      matched.getAttribute("aria-pressed") === "true" ||
      matched.getAttribute("aria-selected") === "true";
    if (!alreadySelected) {
      matched.click();
      await sleep(300);
    }
    return null;
  }

  function isModelMenuItemLocked(item) {
    if (!item) return false;
    return Boolean(item.querySelector('mat-icon[fonticon="lock"], mat-icon[data-mat-icon-name="lock"]'));
  }

  function matchModelMenuItem(items, rawModel) {
    const canonical = resolveCanonicalModel(rawModel);
    const entry = MODEL_KEYWORD_MAP.find((e) => e.canonical === canonical);

    // 1. Locale-agnostic match by data-mode-id or data-test-id="bard-mode-option-<id>".
    if (entry && entry.modeIds && entry.modeIds.length > 0) {
      const byModeId = items.find((item) => {
        const modeId = item.getAttribute("data-mode-id") || "";
        const testId = item.getAttribute("data-test-id") || "";
        return entry.modeIds.some(
          (id) => modeId === id || testId === `bard-mode-option-${id}`
        );
      });
      if (byModeId) {
        return byModeId;
      }
    }

    // 2. Fallback to model keyword / proper noun matching (Hydrogen, Neon, Carbon, Flash, Pro, etc.).
    const keywords = expandKeywordsForQuery(rawModel);
    const byKeyword = items.find((item) => matchesModelKeywords(item.textContent, keywords));
    if (byKeyword) {
      return byKeyword;
    }

    // 3. Locale-agnostic positional fallback for "auto" (first mode option when not Hydrogen/Neon/Carbon).
    if (canonical === "auto" && items.length >= 2) {
      const first = items[0];
      if (
        first &&
        first.hasAttribute("data-mode-id") &&
        !matchesModelKeywords(first.textContent, ["hydrogen", "neon", "carbon"])
      ) {
        return first;
      }
    }

    return null;
  }

  function matchThinkingLevelItem(levelItems, thinkingLevelKey, levelKeywords) {
    const normalizedKeywords = levelKeywords.map((kw) => kw.trim().toLowerCase()).filter(Boolean);

    // Pass 1: exact match against the primary .label element.
    const byLabel = levelItems.find((item) => {
      const labelEl = item.querySelector(".label");
      const label = (labelEl ? labelEl.textContent : "").trim().toLowerCase();
      return Boolean(label && normalizedKeywords.includes(label));
    });
    if (byLabel) {
      return byLabel;
    }

    // Pass 2: exact match against the first whitespace-delimited token of textContent.
    const byFirstToken = levelItems.find((item) => {
      const firstToken = (item.textContent || "").trim().toLowerCase().split(/\s+/)[0] || "";
      return Boolean(firstToken && normalizedKeywords.includes(firstToken));
    });
    if (byFirstToken) {
      return byFirstToken;
    }

    // Pass 3: substring match only on multi-char keywords to avoid single-CJK collisions (e.g. "高" in "快速高效").
    const multiCharKeywords = normalizedKeywords.filter((kw) => kw.length >= 2);
    if (multiCharKeywords.length > 0) {
      const byMultiChar = levelItems.find((item) => matchesModelKeywords(item.textContent, multiCharKeywords));
      if (byMultiChar) {
        return byMultiChar;
      }
    }

    // Pass 4: locale-agnostic positional fallback for the 3-item thinking submenu (low=0, medium=1, high=2).
    if (levelItems.length === 3) {
      const posMap = { low: 0, medium: 1, high: 2 };
      if (Object.prototype.hasOwnProperty.call(posMap, thinkingLevelKey)) {
        return levelItems[posMap[thinkingLevelKey]];
      }
    }

    return null;
  }

  async function selectThinkingLevelInOpenMenu(thinkingLevelKey, picker) {
    const levelKeywords = THINKING_LEVEL_MAP[thinkingLevelKey] || [thinkingLevelKey];
    let trigger = queryFirstVisible(SELECTORS.thinkingLevelTrigger);
    if (!trigger) {
      const items = queryAllCombined(SELECTORS.modelMenuItems).filter(isElementVisible);
      trigger = items.find((item) => matchesModelKeywords(item.textContent, ["思考程度", "thinking level"]));
    }
    if (!trigger) {
      return { foundTrigger: false, error: null };
    }

    const radioSelectors = ['gem-menu-item[role="menuitemradio"]', '[role="menuitemradio"]'];
    const preClickRadios = new Set(queryAllCombined(radioSelectors).filter(isElementVisible));

    if (trigger.getAttribute("aria-expanded") !== "true") {
      trigger.click();
      await sleep(250);
    }

    let levelItems = [];
    const controlsId = trigger.getAttribute("aria-controls");
    if (controlsId) {
      const controlledMenu = document.getElementById(controlsId);
      if (controlledMenu && isElementVisible(controlledMenu)) {
        levelItems = queryAllCombined(radioSelectors, controlledMenu).filter(isElementVisible);
      }
    }
    if (levelItems.length === 0) {
      levelItems = queryAllCombined(SELECTORS.thinkingLevelItems).filter(isElementVisible);
    }
    if (levelItems.length === 0) {
      levelItems = queryAllCombined(radioSelectors).filter(
        (item) => isElementVisible(item) && !preClickRadios.has(item)
      );
    }
    if (levelItems.length === 0) {
      const parentMenu = trigger.closest('gem-menu[data-visible="true"], gem-menu, [role="menu"]');
      const openMenus = queryAllCombined(['gem-menu[data-visible="true"]', '[role="menu"]']).filter(isElementVisible);
      for (const menu of openMenus) {
        if (parentMenu && (menu === parentMenu || menu.contains(trigger))) {
          continue;
        }
        const candidates = queryAllCombined(radioSelectors, menu).filter(isElementVisible);
        if (candidates.length > 0) {
          levelItems = candidates;
          break;
        }
      }
    }

    const matched = matchThinkingLevelItem(levelItems, thinkingLevelKey, levelKeywords);
    if (!matched) {
      await closeMenuIfOpen(picker);
      return {
        foundTrigger: true,
        error: {
          code: "MODEL_NOT_FOUND",
          message: `Requested thinking_level "${thinkingLevelKey}" was not found in Gemini UI.`
        }
      };
    }

    if (matched.getAttribute("aria-checked") !== "true") {
      matched.click();
      await sleep(250);
    }
    await closeMenuIfOpen(picker);
    return { foundTrigger: true, error: null };
  }

  async function selectToolInPlusMenu(rawTool) {
    const toolSpec = resolveToolSpec(rawTool);
    if (!toolSpec) {
      return null;
    }

    const activeChips = queryAllCombined(SELECTORS.activeToolChips).filter(isElementVisible);
    if (activeChips.some((chip) => elementMatchesTool(chip, toolSpec))) {
      return null;
    }

    const toolsBtn = queryFirstVisible(SELECTORS.toolsMenuTrigger);
    if (!toolsBtn) {
      return {
        code: "MODEL_NOT_FOUND",
        message: `Tools menu trigger not found while enabling tool "${rawTool}".`
      };
    }

    toolsBtn.click();
    await sleep(250);

    const findMatchingMenuItem = () => {
      const items = queryAllCombined(SELECTORS.modelMenuItems).filter(isElementVisible);
      return items.find((item) => elementMatchesTool(item, toolSpec));
    };

    let matched = findMatchingMenuItem();
    if (!matched) {
      const submenuTriggers = queryAllCombined([
        'gem-menu-item[aria-haspopup="menu"]',
        '[role="menuitem"][aria-haspopup="menu"]'
      ]).filter(isElementVisible);
      const moreToolsTrigger =
        submenuTriggers[submenuTriggers.length - 1] ||
        submenuTriggers.find((item) => matchesModelKeywords(item.textContent, ["更多工具", "more tools"]));
      if (moreToolsTrigger) {
        moreToolsTrigger.click();
        await sleep(300);
        matched = findMatchingMenuItem();
      }
    }

    if (!matched) {
      await closeMenuIfOpen(toolsBtn);
      return {
        code: "MODEL_NOT_FOUND",
        message: `Requested tool "${rawTool}" was not found in Gemini UI.`
      };
    }

    if (matched.getAttribute("aria-checked") !== "true") {
      matched.click();
      await sleep(250);
    }
    await closeMenuIfOpen(toolsBtn);
    return null;
  }

  async function configureGeminiUI(payload = {}) {
    const rawMode = typeof payload.mode === "string" ? payload.mode.trim().toLowerCase() : "";
    const rawModel = typeof payload.model === "string" ? payload.model.trim() : "";
    let rawThinking = typeof payload.thinking_level === "string" ? payload.thinking_level.trim() : "";
    let rawTool = typeof payload.tool === "string" ? payload.tool.trim() : "";

    if (rawMode === "deep_research" && !rawTool) {
      rawTool = "deep_research";
    }
    const implicitThinking = rawMode === "thinking" && !rawThinking && !rawModel;
    if (implicitThinking) {
      rawThinking = "high";
    }
    const thinkingLevelKey = resolveThinkingLevelKey(rawThinking);

    let targetTopMode = "";
    const explicitTaskRequested = rawMode === "task" || rawMode === "tasks";
    if (explicitTaskRequested) {
      targetTopMode = "task";
    } else if (
      rawMode === "chat" ||
      Boolean(rawTool) ||
      Boolean(thinkingLevelKey) ||
      resolveCanonicalModel(rawModel) === "auto"
    ) {
      targetTopMode = "chat";
    }

    const topModeErr = await selectTopModeIfNeeded(targetTopMode, explicitTaskRequested);
    if (topModeErr) {
      return topModeErr;
    }

    if (rawModel || thinkingLevelKey) {
      const picker = queryFirstVisible(SELECTORS.modelPickerTrigger);
      if (!picker) {
        return {
          code: "MODEL_NOT_FOUND",
          message: `Model picker not found while configuring "${rawModel || thinkingLevelKey}".`
        };
      }

      if (rawModel && rawModel.toLowerCase() !== "default") {
        const keywords = expandKeywordsForQuery(rawModel);
        const alreadyMatches = matchesModelKeywords(picker.textContent, keywords);
        if (!alreadyMatches) {
          picker.click();
          await sleep(250);
          const items = queryAllCombined(SELECTORS.modelMenuItems)
            .filter((item) => isElementVisible(item) && !item.closest(".expand-content"));
          const matched = matchModelMenuItem(items, rawModel);
          if (!matched) {
            await closeMenuIfOpen(picker);
            return {
              code: "MODEL_NOT_FOUND",
              message: `Requested model "${rawModel}" was not found in Gemini UI.`
            };
          }
          if (isModelMenuItemLocked(matched)) {
            await closeMenuIfOpen(picker);
            return {
              code: "MODEL_NOT_FOUND",
              message: `Requested model "${rawModel}" is locked for this Gemini account.`
            };
          }
          if (matched.getAttribute("aria-checked") !== "true") {
            matched.click();
            await sleep(250);
          }
        }
      }

      if (thinkingLevelKey) {
        if (!isModelMenuOpen()) {
          picker.click();
          await sleep(250);
        }
        const tlRes = await selectThinkingLevelInOpenMenu(thinkingLevelKey, picker);
        if (tlRes.error) {
          return tlRes.error;
        }
        if (!tlRes.foundTrigger) {
          if (implicitThinking) {
            const legacyItems = queryAllCombined(SELECTORS.modelMenuItems)
              .filter((item) => isElementVisible(item) && !item.closest(".expand-content"));
            const legacyMatched = legacyItems.find((item) =>
              matchesModelKeywords(item.textContent, expandKeywordsForQuery("thinking"))
            );
            if (legacyMatched) {
              legacyMatched.click();
              await sleep(250);
            } else {
              await closeMenuIfOpen(picker);
              return {
                code: "MODEL_NOT_FOUND",
                message: 'Requested mode "thinking" was not found in Gemini UI.'
              };
            }
          } else {
            await closeMenuIfOpen(picker);
            return {
              code: "MODEL_NOT_FOUND",
              message: `Thinking level selector not found for thinking_level "${thinkingLevelKey}".`
            };
          }
        }
      }

      await closeMenuIfOpen(picker);
    }

    if (rawTool) {
      const toolErr = await selectToolInPlusMenu(rawTool);
      if (toolErr) {
        return toolErr;
      }
    }

    return null;
  }

  async function clickNewChatIfRequested(newChat) {
    if (!newChat) {
      return;
    }
    const btn = queryFirstVisible(SELECTORS.newChatButton);
    if (!btn) {
      throw {
        code: "SELECTOR_NOT_FOUND",
        message: "New chat button not found on Gemini page."
      };
    }
    btn.click();
    await sleep(400);
  }

  function clearEditorDraft(inputEl) {
    inputEl.focus();
    const selection = window.getSelection();
    if (selection && inputEl.isContentEditable) {
      const range = document.createRange();
      range.selectNodeContents(inputEl);
      selection.removeAllRanges();
      selection.addRange(range);
    } else if (typeof inputEl.select === "function") {
      inputEl.select();
    }
    document.execCommand("selectAll", false, null);
    document.execCommand("delete", false, null);
  }

  function readEditorText(inputEl) {
    return (inputEl.value !== undefined ? inputEl.value : inputEl.textContent) || "";
  }

  async function injectPromptText(inputEl, prompt) {
    clearEditorDraft(inputEl);
    inputEl.focus();

    if (prompt.trim().length === 0) {
      return;
    }

    // Primary strategy: synthetic plaintext ClipboardEvent('paste') via DataTransfer.
    // Quill flushes paste mutations asynchronously, so poll briefly before falling back.
    let pasteWorked = false;
    try {
      const dt = new DataTransfer();
      dt.setData("text/plain", prompt);
      const pasteEvent = new ClipboardEvent("paste", {
        bubbles: true,
        cancelable: true,
        clipboardData: dt
      });
      inputEl.dispatchEvent(pasteEvent);

      const pasteDeadline = Date.now() + 200;
      while (true) {
        if (readEditorText(inputEl).trim().length > 0) {
          pasteWorked = true;
          break;
        }
        if (Date.now() >= pasteDeadline) {
          break;
        }
        await sleep(20);
      }
    } catch {
      pasteWorked = false;
    }

    // Fallback: chunked line-by-line insertText + Shift+Enter (never raw '\n' to insertText).
    if (!pasteWorked) {
      clearEditorDraft(inputEl);
      inputEl.focus();
      const lines = prompt.replace(/\r\n/g, "\n").split("\n");
      for (let i = 0; i < lines.length; i += 1) {
        const line = lines[i];
        if (line.length > 0) {
          document.execCommand("insertText", false, line);
        }
        if (i < lines.length - 1) {
          const shiftEnterInit = {
            key: "Enter",
            code: "Enter",
            keyCode: 13,
            which: 13,
            shiftKey: true,
            bubbles: true,
            cancelable: true
          };
          inputEl.dispatchEvent(new KeyboardEvent("keydown", shiftEnterInit));
          inputEl.dispatchEvent(new KeyboardEvent("keypress", shiftEnterInit));
          document.execCommand("insertLineBreak", false, null);
          inputEl.dispatchEvent(new KeyboardEvent("keyup", shiftEnterInit));
        }
      }
      inputEl.dispatchEvent(new Event("input", { bubbles: true }));
    }
  }

  async function waitAndClickSend() {
    const deadline = Date.now() + 1500;
    while (Date.now() < deadline) {
      const btn = queryFirstVisible(SELECTORS.sendButton);
      if (
        btn &&
        !btn.disabled &&
        btn.getAttribute("aria-disabled") !== "true"
      ) {
        btn.click();
        return;
      }
      await sleep(50);
    }
    throw {
      code: "SELECTOR_NOT_FOUND",
      message: "Send button not found or remained disabled after prompt injection."
    };
  }

  function extractLanguageTag(preEl, codeEl) {
    const sources = [
      codeEl ? codeEl.className : "",
      preEl ? preEl.className : ""
    ];
    for (const cls of sources) {
      if (typeof cls !== "string") continue;
      const match = cls.match(/(?:language-|lang-)([a-zA-Z0-9_+#.-]+)/);
      if (match && match[1]) {
        return match[1].toLowerCase();
      }
    }

    // Check Gemini code block header decoration (e.g. "python", "javascript", "go").
    const container = preEl.closest("code-block, .code-block") || preEl.parentElement;
    if (container) {
      const header = container.querySelector(".code-block-decoration, .header-formatted");
      if (header) {
        const spans = header.querySelectorAll("span, div");
        for (const s of spans) {
          if (s.closest("button")) continue;
          const label = (s.textContent || "").trim().toLowerCase();
          if (
            label &&
            label !== "copy code" &&
            label !== "複製程式碼" &&
            !label.includes("copy") &&
            label.length <= 24
          ) {
            return label.replace(/\s+/g, "");
          }
        }
      }
    }

    return "";
  }

  function shouldSkipNode(node) {
    if (node.nodeType !== Node.ELEMENT_NODE) {
      return false;
    }
    if (node.matches(SELECTORS.noiseSelector)) {
      return true;
    }
    const txt = (node.textContent || "").trim();
    if (
      (txt === "Copy code" || txt === "複製程式碼" || txt === "Show thinking" || txt === "顯示思考過程") &&
      node.children.length === 0
    ) {
      return true;
    }
    return false;
  }

  function serializeChildren(node, context) {
    let out = "";
    for (const child of node.childNodes) {
      out += walkDomToMarkdown(child, context);
    }
    return out;
  }

  function serializeTable(tableEl) {
    const rows = Array.from(tableEl.querySelectorAll("tr"));
    if (rows.length === 0) return "";

    const matrix = rows.map((tr) => {
      const cells = Array.from(tr.querySelectorAll("th, td"));
      return cells.map((cell) => {
        const md = serializeChildren(cell, { inTable: true, listDepth: 0 })
          .replace(/\s*\n+\s*/g, " ")
          .replace(/\|/g, "\\|")
          .trim();
        return md;
      });
    });

    const colCount = Math.max(...matrix.map((r) => r.length), 1);
    const padRow = (row) => {
      const copy = row.slice();
      while (copy.length < colCount) copy.push("");
      return `| ${copy.join(" | ")} |`;
    };

    const header = padRow(matrix[0]);
    const separator = `| ${Array(colCount).fill("---").join(" | ")} |`;
    const body = matrix.slice(1).map(padRow);
    return `\n\n${[header, separator, ...body].join("\n")}\n\n`;
  }

  function serializeList(listEl, ordered, context) {
    const depth = context.listDepth || 0;
    const indent = "  ".repeat(depth);
    let index = Number.parseInt(listEl.getAttribute("start") || "1", 10);
    if (Number.isNaN(index)) index = 1;

    const lines = [];
    for (const child of listEl.children) {
      if (child.tagName !== "LI") continue;
      const bullet = ordered ? `${index}. ` : "- ";
      index += 1;
      const raw = serializeChildren(child, { ...context, listDepth: depth + 1 })
        .replace(/^\n+|\n+$/g, "");
      const subLines = raw.split("\n");
      const firstLine = subLines[0] || "";
      const rest = subLines
        .slice(1)
        .map((line) => (line.trim() ? `${indent}  ${line.trimStart()}` : ""))
        .filter((line, idx, arr) => line !== "" || (idx > 0 && arr[idx - 1] !== ""));
      lines.push(`${indent}${bullet}${firstLine.trimStart()}`);
      if (rest.length > 0) {
        lines.push(...rest);
      }
    }

    const joined = lines.join("\n");
    return depth === 0 ? `\n\n${joined}\n\n` : `\n${joined}`;
  }

  function walkDomToMarkdown(node, context = { listDepth: 0, inPre: false, inTable: false }) {
    if (!node) return "";

    if (node.nodeType === Node.TEXT_NODE) {
      const val = node.nodeValue || "";
      if (context.inPre) {
        return val;
      }
      // Collapse pure indentation/source newlines outside <pre> to single spaces.
      return val.replace(/[ \t\r\n]+/g, " ");
    }

    if (node.nodeType !== Node.ELEMENT_NODE) {
      return "";
    }

    if (shouldSkipNode(node)) {
      return "";
    }

    const tag = node.tagName.toUpperCase();

    if (tag === "BR") {
      return "\n";
    }

    if (tag === "HR") {
      return "\n\n---\n\n";
    }

    if (tag === "PRE") {
      const codeEl = node.querySelector("code");
      const lang = extractLanguageTag(node, codeEl);
      const rawCode = (codeEl ? codeEl.textContent : node.textContent) || "";
      const trimmedCode = rawCode.replace(/^\n+|\n+$/g, "");
      const fence = trimmedCode.includes("```") ? "````" : "```";
      return `\n\n${fence}${lang}\n${trimmedCode}\n${fence}\n\n`;
    }

    if (tag === "CODE") {
      const raw = (node.textContent || "").replace(/\s*\n+\s*/g, " ").trim();
      if (!raw) return "";
      const ticks = raw.includes("`") ? "``" : "`";
      return `${ticks}${raw}${ticks}`;
    }

    if (/^H[1-6]$/.test(tag)) {
      const level = Number(tag.slice(1));
      const text = serializeChildren(node, context).trim();
      return text ? `\n\n${"#".repeat(level)} ${text}\n\n` : "";
    }

    if (tag === "P") {
      const text = serializeChildren(node, context).trim();
      if (!text) return "";
      return context.inTable ? `${text} ` : `\n\n${text}\n\n`;
    }

    if (tag === "STRONG" || tag === "B") {
      const inner = serializeChildren(node, context).trim();
      return inner ? `**${inner}**` : "";
    }

    if (tag === "EM" || tag === "I") {
      const inner = serializeChildren(node, context).trim();
      return inner ? `*${inner}*` : "";
    }

    if (tag === "DEL" || tag === "S") {
      const inner = serializeChildren(node, context).trim();
      return inner ? `~~${inner}~~` : "";
    }

    if (tag === "A") {
      const label = serializeChildren(node, context).trim();
      const href = node.getAttribute("href");
      if (!href || href.startsWith("javascript:")) {
        return label;
      }
      return `[${label || node.href}](${node.href})`;
    }

    if (tag === "BLOCKQUOTE") {
      const inner = serializeChildren(node, context).trim();
      if (!inner) return "";
      const quoted = inner
        .split("\n")
        .map((line) => (line.trim() ? `> ${line}` : ">"))
        .join("\n");
      return `\n\n${quoted}\n\n`;
    }

    if (tag === "UL") {
      return serializeList(node, false, context);
    }

    if (tag === "OL") {
      return serializeList(node, true, context);
    }

    if (tag === "TABLE") {
      return serializeTable(node);
    }

    return serializeChildren(node, context);
  }

  function domToMarkdown(rootEl) {
    if (!rootEl) return "";
    const contentRoot = queryFirstVisible(SELECTORS.modelContentRoot, rootEl) || rootEl;
    const raw = walkDomToMarkdown(contentRoot, { listDepth: 0, inPre: false, inTable: false });
    return raw
      .replace(/[ \t]+\n/g, "\n")
      .replace(/\n{3,}/g, "\n\n")
      .trim();
  }

  function extractUserText(userEl) {
    if (!userEl) return "";
    const walker = document.createTreeWalker(userEl, NodeFilter.SHOW_TEXT, {
      acceptNode(node) {
        const parent = node.parentElement;
        if (parent && parent.closest(SELECTORS.noiseSelector)) {
          return NodeFilter.FILTER_REJECT;
        }
        return NodeFilter.FILTER_ACCEPT;
      }
    });
    let text = "";
    let curr;
    while ((curr = walker.nextNode())) {
      text += curr.nodeValue || "";
    }
    return text.trim();
  }

  function emitBackgroundEvent(action, requestId, taskId, payload, error = null) {
    chrome.runtime
      .sendMessage({
        action,
        request_id: requestId,
        task_id: taskId,
        payload,
        error
      })
      .catch(() => {
        // Ignore transient SW wakeup errors; background.js handles session recovery.
      });
  }

  function cleanupActiveTask() {
    if (!activeTask) return;
    if (activeTask.observer) {
      activeTask.observer.disconnect();
    }
    if (activeTask.pollTimer) {
      clearInterval(activeTask.pollTimer);
    }
    activeTask = null;
  }

  function startGenerationMonitor({ requestId, taskId, preSendTurnCount, autoConfirm }) {
    cleanupActiveTask();

    const task = {
      requestId,
      taskId,
      preSendTurnCount,
      autoConfirm: autoConfirm !== false,
      startedAt: Date.now(),
      lastTextChangeAt: Date.now(),
      lastObservedText: "",
      lastStage: "thinking",
      lastProgressSentAt: 0,
      targetTurn: null,
      confirmedResearchPlan: false,
      awaitingNotified: false,
      observer: null,
      pollTimer: null
    };
    activeTask = task;

    function detectStage(turnNode) {
      const startResearchBtn = findStartResearchButton(turnNode || document);
      if (startResearchBtn && !task.autoConfirm) {
        return "awaiting_confirmation";
      }
      if (queryFirstVisible(SELECTORS.thinkingIndicator, turnNode || document)) {
        if (!task.lastObservedText) {
          return "thinking";
        }
      }
      if (task.confirmedResearchPlan) {
        return "researching";
      }
      return task.lastObservedText ? "generating" : "thinking";
    }

    function maybeSendProgress(stage, extra = {}, force = false) {
      const now = Date.now();
      if (!force && stage === task.lastStage && now - task.lastProgressSentAt < PROGRESS_THROTTLE_MS) {
        return;
      }
      task.lastStage = stage;
      task.lastProgressSentAt = now;
      emitBackgroundEvent("task.progress", task.requestId, task.taskId, {
        stage,
        status: stage === "awaiting_confirmation" ? "awaiting_confirmation" : "running",
        progress_hint: extra.progress_hint || `Gemini is ${stage}...`,
        ...extra
      });
    }

    function checkGenerationState() {
      if (activeTask !== task) return;

      const authErr = detectAuthOrCaptchaError();
      if (authErr) {
        cleanupActiveTask();
        emitBackgroundEvent("task.failed", task.requestId, task.taskId, {}, authErr);
        return;
      }

      if (!task.targetTurn || !task.targetTurn.isConnected) {
        const turns = getModelTurns();
        if (turns.length > task.preSendTurnCount) {
          task.targetTurn = turns[turns.length - 1];
          task.lastTextChangeAt = Date.now();
        }
      }

      if (!task.targetTurn) {
        maybeSendProgress("thinking");
        return;
      }

      // Track content mutation timestamps for 1.5s debounce.
      const currentMd = domToMarkdown(task.targetTurn);
      if (currentMd !== task.lastObservedText) {
        task.lastObservedText = currentMd;
        task.lastTextChangeAt = Date.now();
      }

      // Check Deep Research "Start research" confirmation button.
      const startResearchBtn =
        findStartResearchButton(task.targetTurn) || findStartResearchButton(document);
      if (startResearchBtn) {
        if (task.autoConfirm) {
          if (!task.confirmedResearchPlan) {
            task.confirmedResearchPlan = true;
            startResearchBtn.click();
            task.lastTextChangeAt = Date.now();
            maybeSendProgress(
              "researching",
              { progress_hint: "Auto-confirmed Deep Research plan; researching..." },
              true
            );
          }
          return;
        } else {
          if (!task.awaitingNotified) {
            task.awaitingNotified = true;
            const planSummary = domToMarkdown(task.targetTurn);
            maybeSendProgress(
              "awaiting_confirmation",
              {
                status: "awaiting_confirmation",
                progress_hint: "Deep Research plan awaiting user confirmation",
                reply: planSummary,
                plan_summary: planSummary
              },
              true
            );
          }
          return;
        }
      }

      const stage = detectStage(task.targetTurn);
      maybeSendProgress(stage);

      const stopVisible = isStopButtonVisible();
      const actionVisible = hasActionBar(task.targetTurn);
      const stableForMs = Date.now() - task.lastTextChangeAt;

      if (!stopVisible && actionVisible && stableForMs >= TEXT_DEBOUNCE_MS) {
        const reply = domToMarkdown(task.targetTurn);
        const durationMs = Date.now() - task.startedAt;
        cleanupActiveTask();
        emitBackgroundEvent("task.completed", task.requestId, task.taskId, {
          reply,
          conversation_url: window.location.href,
          duration_ms: durationMs
        });
      }
    }

    task.observer = new MutationObserver(() => {
      checkGenerationState();
    });
    task.observer.observe(document.body, {
      childList: true,
      subtree: true,
      characterData: true
    });

    task.pollTimer = setInterval(checkGenerationState, 500);
    checkGenerationState();
  }

  async function handleChatSend(msg) {
    const authErr = detectAuthOrCaptchaError();
    if (authErr) {
      return { ok: false, error: authErr };
    }

    if (activeTask || isStopButtonVisible()) {
      return {
        ok: false,
        error: {
          code: "TAB_BUSY",
          message: "Gemini tab is currently generating another response."
        }
      };
    }

    const payload = msg.payload || {};
    const prompt = typeof payload.prompt === "string" ? payload.prompt : "";
    if (!prompt.trim()) {
      return {
        ok: false,
        error: {
          code: "SELECTOR_NOT_FOUND",
          message: "Prompt must not be empty."
        }
      };
    }

    try {
      await clickNewChatIfRequested(Boolean(payload.new_chat));
      const uiErr = await configureGeminiUI(payload);
      if (uiErr) {
        return { ok: false, error: uiErr };
      }

      const inputEl = queryFirstVisible(SELECTORS.inputBox);
      if (!inputEl) {
        return {
          ok: false,
          error: {
            code: "SELECTOR_NOT_FOUND",
            message: "Gemini input box not found."
          }
        };
      }

      const preSendTurnCount = getModelTurns().length;
      await injectPromptText(inputEl, prompt);
      await waitAndClickSend();

      startGenerationMonitor({
        requestId: msg.request_id,
        taskId: msg.task_id || "",
        preSendTurnCount,
        autoConfirm: payload.auto_confirm !== false
      });

      return { ok: true, accepted: true };
    } catch (err) {
      if (err && typeof err === "object" && err.code) {
        return { ok: false, error: err };
      }
      return {
        ok: false,
        error: {
          code: "SELECTOR_NOT_FOUND",
          message: err instanceof Error ? err.message : String(err)
        }
      };
    }
  }

  async function handleChatAbort() {
    cleanupActiveTask();
    const stopBtn = queryFirstVisible(SELECTORS.stopButton);
    if (stopBtn) {
      stopBtn.click();
      const deadline = Date.now() + 800;
      while (Date.now() < deadline && isStopButtonVisible()) {
        await sleep(50);
      }
    }
    return {
      ok: true,
      aborted: true,
      idle: !isStopButtonVisible()
    };
  }

  function handleChatRead(msg) {
    const authErr = detectAuthOrCaptchaError();
    if (authErr) {
      return { ok: false, error: authErr };
    }

    const latestOnly = msg?.payload?.latest_only !== false;
    if (latestOnly) {
      const modelTurns = getModelTurns();
      const messages = [];
      if (modelTurns.length > 0) {
        const last = modelTurns[modelTurns.length - 1];
        messages.push({
          role: "model",
          content: domToMarkdown(last)
        });
      }
      return {
        ok: true,
        conversation_url: window.location.href,
        messages
      };
    }

    const nodes = Array.from(document.querySelectorAll(SELECTORS.allTurns));
    const messages = [];
    for (const node of nodes) {
      const isModel = SELECTORS.modelTurn.some((sel) => node.matches(sel));
      if (isModel) {
        messages.push({ role: "model", content: domToMarkdown(node) });
      } else {
        messages.push({ role: "user", content: extractUserText(node) });
      }
    }

    return {
      ok: true,
      conversation_url: window.location.href,
      messages
    };
  }

  function handleStatusGet() {
    const authErr = detectAuthOrCaptchaError();
    return {
      ok: true,
      logged_in: !authErr || authErr.code !== "NOT_LOGGED_IN",
      captcha_required: Boolean(authErr && authErr.code === "CAPTCHA_REQUIRED"),
      generating: Boolean(activeTask) || isStopButtonVisible(),
      current_url: window.location.href
    };
  }

  chrome.runtime.onMessage.addListener((msg, _sender, sendResponse) => {
    if (!msg || typeof msg !== "object") {
      return false;
    }

    if (msg.action === "bridge.ping") {
      sendResponse({ pong: true });
      return false;
    }

    if (msg.action === "status.get") {
      sendResponse(handleStatusGet());
      return false;
    }

    if (msg.action === "chat.read") {
      sendResponse(handleChatRead(msg));
      return false;
    }

    if (msg.action === "chat.send") {
      handleChatSend(msg)
        .then((res) => sendResponse(res))
        .catch((err) =>
          sendResponse({
            ok: false,
            error: {
              code: "SELECTOR_NOT_FOUND",
              message: err instanceof Error ? err.message : String(err)
            }
          })
        );
      return true;
    }

    if (msg.action === "chat.abort") {
      handleChatAbort()
        .then((res) => sendResponse(res))
        .catch((err) =>
          sendResponse({
            ok: false,
            error: {
              code: "SELECTOR_NOT_FOUND",
              message: err instanceof Error ? err.message : String(err)
            }
          })
        );
      return true;
    }

    return false;
  });
})();
