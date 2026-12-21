(function () {
  "use strict";

  const i18nNode = document.getElementById("i18n-data");
  const msg = i18nNode ? JSON.parse(i18nNode.textContent || "{}") : {};

  const statusRegion = document.getElementById("status-region");
  const form = document.getElementById("settings-form");
  const tokenInput = document.getElementById("token");
  const tokenWarningRegion = document.getElementById("token-warning-region");
  const regenerateBtn = document.getElementById("regenerate-token-btn");
  const csrfInput = document.getElementById("csrf-token");
  const saveBtn = document.getElementById("save-btn");

  const pluginCard = document.querySelector(".card-plugin");
  const pluginIPSelect = document.getElementById("plugin-ip");
  const downloadPluginLink = document.getElementById("download-plugin-link");
  const pairingStartForm = document.getElementById("pairing-start-form");
  const pairingStartBtn = document.getElementById("pairing-start-btn");
  const pairingStartIPInput = document.getElementById("pairing-start-ip");
  const pairingCancelForm = document.getElementById("pairing-cancel-form");
  const pairingCancelBtn = document.getElementById("pairing-cancel-btn");
  const pairingPanel = document.getElementById("pairing-active-panel");
  const pairingURLRow = document.getElementById("pairing-url-row");
  const pairingURLCode = document.getElementById("pairing-url");
  const pairingURLUnavailable = document.getElementById("pairing-url-unavailable");
  const pairingPINCode = document.getElementById("pairing-pin");
  const pairingRemainingEl = document.getElementById("pairing-remaining");
  const pairingAttemptsEl = document.getElementById("pairing-attempts");

  let currentLANPort = pluginCard ? Number(pluginCard.getAttribute("data-lan-port") || "8765") : 8765;
  let watchedSessionID = pluginCard ? Number(pluginCard.getAttribute("data-pairing-session-id") || "0") : 0;
  let pairingRemainingSec = pluginCard ? Number(pluginCard.getAttribute("data-pairing-remaining") || "0") : 0;
  let pairingCountdownTimer = null;
  let pairingPollTimer = null;

  const copiedTimers = new WeakMap();

  let lastShortWarningVisible = Boolean(
    tokenWarningRegion && tokenWarningRegion.children.length > 0
  );

  function announceStatus(text, isError) {
    if (!statusRegion) return;
    statusRegion.textContent = "";
    const p = document.createElement("p");
    p.className = "status-banner " + (isError ? "status-error" : "status-ok");
    p.textContent = text;
    // Brief reflow ensures screen readers re-announce identical repeated messages (e.g. Copy twice).
    requestAnimationFrame(function () {
      statusRegion.appendChild(p);
    });
  }

  function flashCopiedButton(btn) {
    if (!btn) return;
    const prevTimer = copiedTimers.get(btn);
    if (prevTimer) {
      clearTimeout(prevTimer);
    }
    btn.classList.add("is-copied");
    const timer = setTimeout(function () {
      btn.classList.remove("is-copied");
      copiedTimers.delete(btn);
    }, 1600);
    copiedTimers.set(btn, timer);
  }

  function updateShortTokenWarning() {
    if (!tokenInput || !tokenWarningRegion) return;
    const trimmed = tokenInput.value.trim();
    const runeCount = Array.from(trimmed).length;
    const shouldWarn = runeCount > 0 && runeCount < 8;

    if (shouldWarn === lastShortWarningVisible) {
      return;
    }
    lastShortWarningVisible = shouldWarn;
    tokenWarningRegion.textContent = "";
    if (shouldWarn) {
      const p = document.createElement("p");
      p.className = "warning";
      p.textContent = msg.tokenShortWarning || "";
      tokenWarningRegion.appendChild(p);
    }
  }

  async function copyText(text, kind, btn) {
    if (!text) return;
    let ok = false;
    if (navigator.clipboard && navigator.clipboard.writeText) {
      try {
        await navigator.clipboard.writeText(text);
        ok = true;
      } catch (_) {
        ok = false;
      }
    }
    if (!ok) {
      const ta = document.createElement("textarea");
      ta.value = text;
      ta.setAttribute("readonly", "");
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      try {
        ok = document.execCommand("copy");
      } catch (_) {
        ok = false;
      }
      document.body.removeChild(ta);
    }

    if (!ok) {
      announceStatus(msg.copyFailed || "Copy failed", true);
      return;
    }

    flashCopiedButton(btn);

    if (kind === "ip") {
      announceStatus(msg.copiedIP || "Copied", false);
    } else if (kind === "port") {
      announceStatus(msg.copiedPort || "Copied", false);
    } else if (kind === "token") {
      announceStatus(msg.copiedToken || "Copied", false);
    } else if (kind === "url") {
      announceStatus(msg.copiedURL || "Copied", false);
    } else if (kind === "pin") {
      announceStatus(msg.copiedPIN || "Copied", false);
    }
  }

  document.addEventListener("click", function (event) {
    const btn = event.target.closest("[data-copy-text], [data-copy-from]");
    if (!btn) return;
    const kind = btn.getAttribute("data-copy-kind") || "";
    const direct = btn.getAttribute("data-copy-text");
    if (direct !== null) {
      copyText(direct, kind, btn);
      return;
    }
    const sourceId = btn.getAttribute("data-copy-from");
    if (sourceId) {
      const el = document.getElementById(sourceId);
      if (el) {
        copyText((el.value || el.textContent || "").trim(), kind, btn);
      }
    }
  });

  if (tokenInput) {
    tokenInput.addEventListener("input", updateShortTokenWarning);
  }

  if (regenerateBtn && tokenInput && csrfInput) {
    regenerateBtn.addEventListener("click", async function (event) {
      event.preventDefault();
      regenerateBtn.disabled = true;
      try {
        const resp = await fetch("/api/token/generate", {
          method: "POST",
          headers: {
            Accept: "application/json",
            "X-CSRF-Token": csrfInput.value,
          },
        });
        const data = await resp.json();
        if (!resp.ok || !data.ok || !data.token) {
          announceStatus(data.message || msg.requestFailed || "Error", true);
          return;
        }
        tokenInput.value = data.token;
        updateShortTokenWarning();
        announceStatus(msg.tokenRegenerated || "", false);
      } catch (_) {
        announceStatus(msg.requestFailed || "Error", true);
      } finally {
        regenerateBtn.disabled = false;
      }
    });
  }

  if (form && csrfInput) {
    form.addEventListener("submit", async function (event) {
      event.preventDefault();
      if (saveBtn) saveBtn.disabled = true;
      try {
        const body = new URLSearchParams(new FormData(form));
        const resp = await fetch(form.action, {
          method: "POST",
          headers: {
            Accept: "application/json",
            "Content-Type": "application/x-www-form-urlencoded;charset=UTF-8",
            "X-CSRF-Token": csrfInput.value,
          },
          body: body.toString(),
        });
        const data = await resp.json();
        if (!resp.ok || !data.ok) {
          announceStatus(data.message || msg.saveFailed || "Error", true);
          return;
        }
        if (data.config && tokenInput) {
          tokenInput.value = data.config.token;
          updateShortTokenWarning();
        }
        if (data.config && data.config.lan_port) {
          currentLANPort = Number(data.config.lan_port);
          updateSelectedPluginIPUI();
        }
        if (data.pairing_closed) {
          hidePairingPanel();
        }
        if (data.reload) {
          const url = new URL(window.location.href);
          url.searchParams.set("status", data.message || "");
          url.searchParams.delete("error");
          window.location.assign(url.toString());
          return;
        }
        announceStatus(data.message || "", false);
      } catch (_) {
        announceStatus(msg.requestFailed || "Error", true);
      } finally {
        if (saveBtn) saveBtn.disabled = false;
      }
    });
  }

  function getSelectedPluginIP() {
    if (pluginIPSelect) {
      return pluginIPSelect.value.trim();
    }
    if (pluginCard) {
      return (pluginCard.getAttribute("data-selected-ip") || "").trim();
    }
    return "";
  }

  function formatMMSS(totalSec) {
    const s = Math.max(0, Math.floor(totalSec));
    const mins = String(Math.floor(s / 60)).padStart(2, "0");
    const secs = String(s % 60).padStart(2, "0");
    return mins + ":" + secs;
  }

  function updateSelectedPluginIPUI() {
    const ip = getSelectedPluginIP();
    if (pairingStartIPInput) {
      pairingStartIPInput.value = ip;
    }
    if (downloadPluginLink) {
      downloadPluginLink.href = ip
        ? "/download/flyclip.lua?ip=" + encodeURIComponent(ip)
        : "/download/flyclip.lua";
    }
    if (pairingPanel && !pairingPanel.hidden && ip && pairingURLCode && pairingURLRow) {
      pairingURLCode.textContent = "http://" + ip + ":" + currentLANPort;
      pairingURLRow.hidden = false;
      if (pairingURLUnavailable) pairingURLUnavailable.hidden = true;
    }
  }

  function stopPairingTimers() {
    if (pairingCountdownTimer) {
      clearInterval(pairingCountdownTimer);
      pairingCountdownTimer = null;
    }
    if (pairingPollTimer) {
      clearInterval(pairingPollTimer);
      pairingPollTimer = null;
    }
  }

  function hidePairingPanel() {
    stopPairingTimers();
    watchedSessionID = 0;
    pairingRemainingSec = 0;
    if (pairingPanel) {
      pairingPanel.hidden = true;
    }
    if (pairingPINCode) {
      pairingPINCode.textContent = "";
      pairingPINCode.removeAttribute("aria-label");
    }
  }

  function applyPairingPayload(data) {
    if (!data || !data.status) return;
    if (data.lan_port) {
      currentLANPort = Number(data.lan_port);
    }

    const st = data.status;
    if (!st.active) {
      const wasWatching = watchedSessionID > 0 && st.session_id === watchedSessionID;
      hidePairingPanel();
      if (wasWatching && data.outcome_message) {
        announceStatus(data.outcome_message, Boolean(data.outcome_is_error));
        if (pairingStartBtn) {
          pairingStartBtn.focus();
        }
      }
      return;
    }

    watchedSessionID = Number(st.session_id || 0);
    pairingRemainingSec = Number(st.remaining_seconds || 0);

    if (pairingURLCode && pairingURLRow && pairingURLUnavailable) {
      if (data.url) {
        pairingURLCode.textContent = data.url;
        pairingURLRow.hidden = false;
        pairingURLUnavailable.hidden = true;
      } else {
        pairingURLRow.hidden = true;
        pairingURLUnavailable.textContent = data.url_unavailable || "";
        pairingURLUnavailable.hidden = false;
      }
    }
    if (pairingPINCode) {
      pairingPINCode.textContent = st.pin || "";
      if (data.pin_aria) {
        pairingPINCode.setAttribute("aria-label", data.pin_aria);
      }
    }
    if (pairingRemainingEl) {
      pairingRemainingEl.textContent = formatMMSS(pairingRemainingSec);
    }
    if (pairingAttemptsEl) {
      pairingAttemptsEl.textContent = String(st.attempts_remaining);
    }
    if (pairingPanel) {
      pairingPanel.hidden = false;
    }
    startPairingTimers();
  }

  async function pollPairingStatus() {
    try {
      const ip = getSelectedPluginIP();
      const qs = ip ? "?ip=" + encodeURIComponent(ip) : "";
      const resp = await fetch("/api/pairing/status" + qs, {
        headers: { Accept: "application/json" },
      });
      if (!resp.ok) return;
      const data = await resp.json();
      applyPairingPayload(data);
    } catch (_) {
      // Ignore transient poll errors; next tick will retry.
    }
  }

  function startPairingTimers() {
    if (!pairingCountdownTimer) {
      pairingCountdownTimer = setInterval(function () {
        if (pairingRemainingSec > 0) {
          pairingRemainingSec -= 1;
          if (pairingRemainingEl) {
            pairingRemainingEl.textContent = formatMMSS(pairingRemainingSec);
          }
        }
      }, 1000);
    }
    if (!pairingPollTimer) {
      pairingPollTimer = setInterval(pollPairingStatus, 2000);
    }
  }

  if (pluginIPSelect) {
    pluginIPSelect.addEventListener("change", updateSelectedPluginIPUI);
  }

  if (pairingStartForm && csrfInput) {
    pairingStartForm.addEventListener("submit", async function (event) {
      event.preventDefault();
      if (pairingStartBtn) pairingStartBtn.disabled = true;
      try {
        const body = new URLSearchParams();
        body.set("csrf_token", csrfInput.value);
        const ip = getSelectedPluginIP();
        if (ip) body.set("ip", ip);

        const resp = await fetch("/api/pairing/start", {
          method: "POST",
          headers: {
            Accept: "application/json",
            "Content-Type": "application/x-www-form-urlencoded;charset=UTF-8",
            "X-CSRF-Token": csrfInput.value,
          },
          body: body.toString(),
        });
        const data = await resp.json();
        if (!resp.ok || !data.ok) {
          announceStatus(data.message || msg.pairingStartFailed || "Error", true);
          return;
        }
        applyPairingPayload(data);
        if (pairingPanel) {
          pairingPanel.focus();
        }
        announceStatus(data.message || "", false);
      } catch (_) {
        announceStatus(msg.requestFailed || "Error", true);
      } finally {
        if (pairingStartBtn) pairingStartBtn.disabled = false;
      }
    });
  }

  if (pairingCancelForm && csrfInput) {
    pairingCancelForm.addEventListener("submit", async function (event) {
      event.preventDefault();
      if (pairingCancelBtn) pairingCancelBtn.disabled = true;
      try {
        const resp = await fetch("/api/pairing/cancel", {
          method: "POST",
          headers: {
            Accept: "application/json",
            "X-CSRF-Token": csrfInput.value,
          },
        });
        const data = await resp.json();
        if (!resp.ok || !data.ok) {
          announceStatus(data.message || msg.requestFailed || "Error", true);
          return;
        }
        hidePairingPanel();
        if (pairingStartBtn) {
          pairingStartBtn.focus();
        }
        announceStatus(data.message || "", false);
      } catch (_) {
        announceStatus(msg.requestFailed || "Error", true);
      } finally {
        if (pairingCancelBtn) pairingCancelBtn.disabled = false;
      }
    });
  }

  if (pluginCard && pluginCard.getAttribute("data-pairing-active") === "1" && watchedSessionID > 0) {
    startPairingTimers();
  }
})();
