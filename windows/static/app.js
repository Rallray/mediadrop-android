(() => {
  const els = {
    statusDot: document.getElementById("status-dot"),
    statusText: document.getElementById("status-text"),
    updateEngineBtn: document.getElementById("update-engine-btn"),
    bootstrapBanner: document.getElementById("bootstrap-banner"),
    bootstrapMessage: document.getElementById("bootstrap-message"),
    bootstrapProgressFill: document.getElementById("bootstrap-progress-fill"),
    retryBootstrapBtn: document.getElementById("retry-bootstrap-btn"),
    inspectForm: document.getElementById("inspect-form"),
    urlInput: document.getElementById("url-input"),
    clearBtn: document.getElementById("clear-btn"),
    pasteBtn: document.getElementById("paste-btn"),
    inspectBtn: document.getElementById("inspect-btn"),
    inspectBtnLabel: document.querySelector("#inspect-btn .btn-label"),
    inspectBtnSpinner: document.querySelector("#inspect-btn .btn-spinner"),
    alertBox: document.getElementById("alert-box"),
    alertMessage: document.getElementById("alert-message"),

    previewCard: document.getElementById("preview-card"),
    mediaThumb: document.getElementById("media-thumb"),
    mediaPlatform: document.getElementById("media-platform"),
    mediaDuration: document.getElementById("media-duration"),
    mediaTitle: document.getElementById("media-title"),
    mediaUploader: document.getElementById("media-uploader"),
    mediaSourceLink: document.getElementById("media-source-link"),
    fmtMp4Btn: document.getElementById("fmt-mp4-btn"),
    fmtMp3Btn: document.getElementById("fmt-mp3-btn"),
    qualityLabel: document.getElementById("quality-label"),
    qualityGrid: document.getElementById("quality-grid"),
    autoSaveToggle: document.getElementById("auto-save-toggle"),
    autoSaveLabelSpan: document.querySelector('label[for="auto-save-toggle"] span'),
    startDownloadBtn: document.getElementById("start-download-btn"),
    startDownloadLabel: document.getElementById("start-download-label"),

    downloadsSection: document.getElementById("downloads-section"),
    taskCount: document.getElementById("task-count"),
    openFolderBtn: document.getElementById("open-folder-btn"),
    downloadsList: document.getElementById("downloads-list"),
  };

  const state = {
    media: null,
    selectedFormat: "mp4",
    selectedQuality: "best",
    tasks: [],
    autoTriggeredIds: new Set(),
    pollTimer: null,
    healthTimer: null,
    isDesktop: false,
    desktopToggleInitialized: false,
    engineReady: true,
  };

  function showError(msg) {
    els.alertMessage.textContent = msg;
    els.alertBox.classList.remove("hidden");
  }

  function clearError() {
    els.alertBox.classList.add("hidden");
    els.alertMessage.textContent = "";
  }

  function setInspectLoading(loading) {
    els.inspectBtn.disabled = loading || !state.engineReady;
    els.urlInput.disabled = loading;
    els.inspectBtnLabel.textContent = loading ? "解析中..." : "解析連結";
    els.inspectBtnSpinner.classList.toggle("hidden", !loading);
  }

  function formatBytes(bytes) {
    if (!bytes || bytes <= 0) return "";
    const units = ["B", "KB", "MB", "GB"];
    let val = bytes;
    let idx = 0;
    while (val >= 1024 && idx < units.length - 1) {
      val /= 1024;
      idx += 1;
    }
    return `${val.toFixed(val >= 100 || idx === 0 ? 0 : 1)} ${units[idx]}`;
  }

  function formatEta(seconds) {
    if (seconds == null || seconds <= 0) return "";
    const m = Math.floor(seconds / 60);
    const s = Math.floor(seconds % 60);
    return m > 0 ? `剩餘 ${m}分${s}秒` : `剩餘 ${s}秒`;
  }

  function escapeHtml(str) {
    const div = document.createElement("div");
    div.textContent = str ?? "";
    return div.innerHTML;
  }

  function scheduleHealthCheck() {
    if (state.healthTimer) return;
    state.healthTimer = setTimeout(() => {
      state.healthTimer = null;
      checkHealth();
    }, 800);
  }

  function stopHealthCheck() {
    if (state.healthTimer) {
      clearTimeout(state.healthTimer);
      state.healthTimer = null;
    }
  }

  async function checkHealth() {
    try {
      const res = await fetch("/api/health");
      if (!res.ok) throw new Error("health check failed");
      const data = await res.json();

      if (data.can_update_engine && els.updateEngineBtn) {
        els.updateEngineBtn.classList.remove("hidden");
      }
      if (data.can_open_folder && els.openFolderBtn) {
        els.openFolderBtn.classList.remove("hidden");
      }
      if (data.server_mode === "desktop" && data.auto_save_dir) {
        state.isDesktop = true;
        if (!state.desktopToggleInitialized) {
          state.desktopToggleInitialized = true;
          els.autoSaveToggle.checked = false;
          if (els.autoSaveLabelSpan) {
            els.autoSaveLabelSpan.textContent = "同時透過瀏覽器另存副本（已自動存入 下載/MediaDrop）";
          }
        }
      }

      if (data.engine_state === "downloading") {
        state.engineReady = false;
        els.statusDot.className = "status-dot loading";
        els.statusText.textContent = data.engine_message || "正在初始化元件...";
        els.bootstrapBanner.classList.remove("hidden");
        els.retryBootstrapBtn.classList.add("hidden");
        els.bootstrapMessage.textContent = data.engine_message || "首次啟動正在下載必要元件...";
        const pct = Math.max(5, Math.min(100, Number(data.engine_percent) || 5));
        els.bootstrapProgressFill.className = "progress-fill processing";
        els.bootstrapProgressFill.style.width = `${pct}%`;
        els.inspectBtn.disabled = true;
        scheduleHealthCheck();
        return;
      }

      if (data.engine_state === "error") {
        state.engineReady = false;
        stopHealthCheck();
        els.statusDot.className = "status-dot error";
        els.statusText.textContent = "元件初始化失敗";
        els.bootstrapBanner.classList.remove("hidden");
        els.retryBootstrapBtn.classList.remove("hidden");
        els.bootstrapMessage.textContent = data.engine_message || "下載必要元件失敗，請確認網路連線後重試。";
        els.bootstrapProgressFill.className = "progress-fill failed";
        els.bootstrapProgressFill.style.width = "100%";
        els.inspectBtn.disabled = true;
        return;
      }

      state.engineReady = true;
      stopHealthCheck();
      els.bootstrapBanner.classList.add("hidden");
      els.inspectBtn.disabled = false;

      if (data.ffmpeg_available) {
        els.statusDot.className = "status-dot ready";
        els.statusText.textContent = `yt-dlp ${data.yt_dlp_version} · ffmpeg 就緒`;
      } else {
        els.statusDot.className = "status-dot error";
        els.statusText.textContent = "缺少 ffmpeg";
      }
    } catch {
      els.statusDot.className = "status-dot error";
      els.statusText.textContent = "無法連線至後端";
    }
  }

  function renderQualities() {
    if (!state.media) return;
    const isMp3 = state.selectedFormat === "mp3";
    const options = isMp3 ? state.media.audio_qualities : state.media.resolutions;
    els.qualityLabel.textContent = isMp3 ? "音訊位元率 (MP3)" : "影片畫質 (MP4)";

    if (!options || options.length === 0) {
      els.qualityGrid.innerHTML = "";
      return;
    }

    const validValues = options.map((o) => o.value);
    if (!validValues.includes(state.selectedQuality)) {
      state.selectedQuality = isMp3 ? "192" : options[0].value;
    }

    els.qualityGrid.innerHTML = "";
    options.forEach((opt) => {
      const btn = document.createElement("button");
      btn.type = "button";
      btn.className = `quality-chip${opt.value === state.selectedQuality ? " active" : ""}`;
      btn.setAttribute("role", "radio");
      btn.setAttribute("aria-checked", String(opt.value === state.selectedQuality));
      btn.dataset.quality = opt.value;

      const labelSpan = document.createElement("span");
      labelSpan.textContent = opt.label;
      btn.appendChild(labelSpan);

      if (opt.badge) {
        const badgeSpan = document.createElement("span");
        badgeSpan.className = "quality-badge";
        badgeSpan.textContent = opt.badge;
        btn.appendChild(badgeSpan);
      }

      btn.addEventListener("click", () => {
        state.selectedQuality = opt.value;
        renderQualities();
      });

      els.qualityGrid.appendChild(btn);
    });

    els.startDownloadLabel.textContent = isMp3 ? "開始下載 MP3" : "開始下載 MP4";
  }

  function selectFormat(fmt) {
    if (fmt === "mp4" && state.media && state.media.is_audio_only) {
      return;
    }
    state.selectedFormat = fmt;
    const isMp4 = fmt === "mp4";

    els.fmtMp4Btn.classList.toggle("active", isMp4);
    els.fmtMp4Btn.setAttribute("aria-checked", String(isMp4));

    els.fmtMp3Btn.classList.toggle("active", !isMp4);
    els.fmtMp3Btn.setAttribute("aria-checked", String(!isMp4));

    state.selectedQuality = isMp4 ? "best" : "192";
    renderQualities();
  }

  function renderPreview(info) {
    state.media = info;
    els.mediaTitle.textContent = info.title;
    els.mediaTitle.title = info.title;
    els.mediaUploader.textContent = info.uploader;
    els.mediaPlatform.textContent = info.platform;
    els.mediaDuration.textContent = info.duration_string || "--:--";
    els.mediaSourceLink.href = info.webpage_url || info.url;

    if (info.thumbnail) {
      els.mediaThumb.src = info.thumbnail;
      els.mediaThumb.classList.remove("hidden");
    } else {
      els.mediaThumb.removeAttribute("src");
      els.mediaThumb.classList.add("hidden");
    }

    els.fmtMp4Btn.disabled = Boolean(info.is_audio_only);
    selectFormat(info.is_audio_only ? "mp3" : "mp4");
    els.previewCard.classList.remove("hidden");
  }

  function extractUrlFromText(raw) {
    const trimmed = (raw || "").trim();
    if (!trimmed) return "";
    if (/^https?:\/\//i.test(trimmed)) return trimmed;
    const match = trimmed.match(/https?:\/\/\S+/i);
    return match ? match[0].replace(/[.,);!?。，！？】」》）]+$/, "") : trimmed;
  }

  function isValidHttpUrl(value) {
    try {
      const parsed = new URL(value);
      return (parsed.protocol === "http:" || parsed.protocol === "https:") && Boolean(parsed.hostname);
    } catch {
      return false;
    }
  }

  async function inspectUrl(url) {
    clearError();
    const extracted = extractUrlFromText(url);
    if (!extracted) {
      showError("請先貼上影片或音訊連結。");
      return;
    }
    if (!isValidHttpUrl(extracted)) {
      showError("連結格式無效，請輸入以 http:// 或 https:// 開頭的完整網址。");
      return;
    }
    if (extracted !== els.urlInput.value.trim()) {
      els.urlInput.value = extracted;
      els.clearBtn.classList.remove("hidden");
    }

    setInspectLoading(true);
    try {
      const res = await fetch("/api/inspect", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ url: extracted }),
      });
      const text = await res.text();
      let data = {};
      try {
        data = text ? JSON.parse(text) : {};
      } catch {
        data = {};
      }
      if (!res.ok) {
        showError(data.detail || `無法解析此連結（HTTP ${res.status}），請確認網址是否正確。`);
        return;
      }
      renderPreview(data);
    } catch {
      showError("連線失敗，請確認本機伺服器是否正在運作。");
    } finally {
      setInspectLoading(false);
    }
  }

  function triggerFileDownload(taskId) {
    const link = document.createElement("a");
    link.href = `/api/downloads/${encodeURIComponent(taskId)}/file`;
    link.rel = "noopener";
    document.body.appendChild(link);
    link.click();
    link.remove();
  }

  async function startDownload() {
    if (!state.media) return;
    clearError();
    els.startDownloadBtn.disabled = true;

    try {
      const res = await fetch("/api/downloads", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          url: state.media.url,
          format: state.selectedFormat,
          quality: state.selectedQuality,
          title: state.media.title,
          platform: state.media.platform,
          thumbnail: state.media.thumbnail,
        }),
      });
      const data = await res.json();
      if (!res.ok) {
        showError(data.detail || "無法建立下載任務。");
        return;
      }
      await refreshTasks();
      ensurePolling();
    } catch {
      showError("建立下載任務失敗，請再試一次。");
    } finally {
      els.startDownloadBtn.disabled = false;
    }
  }

  async function deleteTask(taskId) {
    try {
      await fetch(`/api/downloads/${encodeURIComponent(taskId)}`, {
        method: "DELETE",
      });
      state.tasks = state.tasks.filter((t) => t.id !== taskId);
      renderTasks();
    } catch {
      showError("移除任務失敗。");
    }
  }

  function renderTasks() {
    if (!state.tasks.length) {
      els.downloadsSection.classList.add("hidden");
      return;
    }

    els.downloadsSection.classList.remove("hidden");
    els.taskCount.textContent = `${state.tasks.length} 項任務`;

    els.downloadsList.innerHTML = state.tasks
      .map((task) => {
        const qualityTag =
          task.format === "mp3"
            ? `${task.quality}k`
            : task.quality === "best"
              ? "最佳"
              : `${task.quality}p`;

        const metaParts = [task.platform, task.stage];
        if (task.status === "downloading") {
          metaParts.push(`${task.percent.toFixed(1)}%`);
          if (task.speed > 0) metaParts.push(`${formatBytes(task.speed)}/s`);
          const eta = formatEta(task.eta);
          if (eta) metaParts.push(eta);
        } else if (task.status === "completed" && task.file_size > 0) {
          metaParts.push(formatBytes(task.file_size));
        }

        const fillClass =
          task.status === "completed"
            ? "completed"
            : task.status === "processing"
              ? "processing"
              : task.status === "failed"
                ? "failed"
                : "";

        const barWidth = task.status === "completed" ? 100 : Math.max(task.percent || 4, 4);

        const saveBtnHtml =
          task.status === "completed"
            ? `<a class="btn-save" href="/api/downloads/${encodeURIComponent(task.id)}/file" download>
                <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                  <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"></path>
                  <polyline points="7 10 12 15 17 10"></polyline>
                  <line x1="12" y1="15" x2="12" y2="3"></line>
                </svg>
                儲存檔案
              </a>`
            : "";

        const errorHtml = task.error
          ? `<p class="task-error">${escapeHtml(task.error)}</p>`
          : "";

        return `
          <article class="task-item" data-task-id="${escapeHtml(task.id)}">
            <div class="task-top">
              <div class="task-info">
                <div class="task-title-row">
                  <span class="format-pill ${escapeHtml(task.format)}">${escapeHtml(task.format)} · ${escapeHtml(qualityTag)}</span>
                  <span class="task-title" title="${escapeHtml(task.title)}">${escapeHtml(task.title)}</span>
                </div>
                <div class="task-submeta">${metaParts.map(escapeHtml).join(" · ")}</div>
              </div>
              <div class="task-actions">
                ${saveBtnHtml}
                <button type="button" class="icon-btn delete-task-btn" data-id="${escapeHtml(task.id)}" aria-label="移除任務" title="移除">
                  <svg width="15" height="15" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
                    <path d="M3 6h18"></path>
                    <path d="M19 6v14c0 1-1 2-2 2H7c-1 0-2-1-2-2V6"></path>
                    <path d="M8 6V4c0-1 1-2 2-2h4c1 0 2 1 2 2v2"></path>
                  </svg>
                </button>
              </div>
            </div>
            <div class="progress-track" aria-hidden="true">
              <div class="progress-fill ${fillClass}" style="width: ${barWidth}%"></div>
            </div>
            ${errorHtml}
          </article>
        `;
      })
      .join("");

    els.downloadsList.querySelectorAll(".delete-task-btn").forEach((btn) => {
      btn.addEventListener("click", () => deleteTask(btn.dataset.id));
    });
  }

  async function refreshTasks(isInitialLoad = false) {
    try {
      const res = await fetch("/api/downloads");
      if (!res.ok) return;
      const tasks = await res.json();

      if (isInitialLoad) {
        tasks.forEach((t) => {
          if (t.status === "completed") {
            state.autoTriggeredIds.add(t.id);
          }
        });
      } else {
        tasks.forEach((t) => {
          if (t.status === "completed" && !state.autoTriggeredIds.has(t.id)) {
            if (state.isDesktop && t.saved_copy_path && !els.autoSaveToggle.checked) {
              state.autoTriggeredIds.add(t.id);
            } else if (els.autoSaveToggle.checked) {
              state.autoTriggeredIds.add(t.id);
              triggerFileDownload(t.id);
            }
          }
        });
      }

      state.tasks = tasks;
      renderTasks();

      const hasActive = tasks.some(
        (t) => t.status === "queued" || t.status === "downloading" || t.status === "processing"
      );
      if (!hasActive && state.pollTimer) {
        clearInterval(state.pollTimer);
        state.pollTimer = null;
      }
    } catch {
      // Ignore transient poll errors
    }
  }

  function ensurePolling() {
    if (state.pollTimer) return;
    state.pollTimer = setInterval(() => refreshTasks(false), 900);
  }

  // Event bindings
  els.urlInput.addEventListener("input", () => {
    const hasValue = els.urlInput.value.trim().length > 0;
    els.clearBtn.classList.toggle("hidden", !hasValue);
  });

  els.clearBtn.addEventListener("click", () => {
    els.urlInput.value = "";
    els.clearBtn.classList.add("hidden");
    clearError();
    els.urlInput.focus();
  });

  els.pasteBtn.addEventListener("click", async () => {
    try {
      const text = await navigator.clipboard.readText();
      if (text) {
        const cleaned = extractUrlFromText(text);
        els.urlInput.value = cleaned;
        els.clearBtn.classList.remove("hidden");
        clearError();
        els.urlInput.focus();
      }
    } catch {
      showError("瀏覽器未授權讀取剪貼簿，請長按輸入框選擇「貼上」。");
    }
  });

  els.inspectForm.addEventListener("submit", (e) => {
    e.preventDefault();
    if (!state.engineReady) {
      showError("元件仍在初始化，請稍候完成後再試。");
      return;
    }
    inspectUrl(els.urlInput.value);
  });

  if (els.updateEngineBtn) {
    els.updateEngineBtn.addEventListener("click", async () => {
      clearError();
      els.updateEngineBtn.disabled = true;
      els.updateEngineBtn.textContent = "更新中...";
      try {
        const res = await fetch("/api/engine/update", { method: "POST" });
        const data = await res.json().catch(() => ({}));
        if (!res.ok) {
          showError(data.detail || "更新 yt-dlp 失敗，請確認網路連線。");
        } else if (data.yt_dlp_version) {
          els.statusText.textContent = data.message || `yt-dlp 已更新至 ${data.yt_dlp_version}`;
        }
      } catch {
        showError("無法連線至後端進行更新。");
      } finally {
        els.updateEngineBtn.disabled = false;
        els.updateEngineBtn.textContent = "更新引擎";
        checkHealth();
      }
    });
  }

  if (els.retryBootstrapBtn) {
    els.retryBootstrapBtn.addEventListener("click", async () => {
      clearError();
      els.retryBootstrapBtn.disabled = true;
      try {
        await fetch("/api/engine/retry", { method: "POST" });
      } catch {
        // checkHealth will surface the state
      } finally {
        els.retryBootstrapBtn.disabled = false;
        checkHealth();
      }
    });
  }

  if (els.openFolderBtn) {
    els.openFolderBtn.addEventListener("click", async () => {
      clearError();
      try {
        const res = await fetch("/api/open-downloads", { method: "POST" });
        if (!res.ok) {
          const data = await res.json().catch(() => ({}));
          showError(data.detail || "無法開啟下載資料夾。");
        }
      } catch {
        showError("無法連線至後端開啟資料夾。");
      }
    });
  }

  els.fmtMp4Btn.addEventListener("click", () => selectFormat("mp4"));
  els.fmtMp3Btn.addEventListener("click", () => selectFormat("mp3"));
  els.startDownloadBtn.addEventListener("click", startDownload);

  function handleSharedQueryParams() {
    const params = new URLSearchParams(window.location.search);
    const shared = params.get("url") || params.get("text") || "";
    const extracted = extractUrlFromText(shared);
    if (extracted && isValidHttpUrl(extracted)) {
      els.urlInput.value = extracted;
      els.clearBtn.classList.remove("hidden");
      window.history.replaceState({}, document.title, window.location.pathname);
      inspectUrl(extracted);
    }
  }

  if ("serviceWorker" in navigator) {
    window.addEventListener("load", () => {
      navigator.serviceWorker.register("/sw.js").catch(() => {});
    });
  }

  // Initialize
  checkHealth();
  handleSharedQueryParams();
  refreshTasks(true).then(() => {
    if (state.tasks.some((t) => ["queued", "downloading", "processing"].includes(t.status))) {
      ensurePolling();
    }
  });
})();
