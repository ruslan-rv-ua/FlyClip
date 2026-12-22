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
  const pairingDialog = document.getElementById("pairing-dialog");
  const pairingDialogStatus = document.getElementById("pairing-dialog-status");
  const pairingDescURL = document.getElementById("pairing-desc-url");
  const pairingDescPIN = document.getElementById("pairing-desc-pin");
  const pairingURLRow = document.getElementById("pairing-url-row");
  const pairingURLCode = document.getElementById("pairing-url");
  const pairingURLUnavailable = document.getElementById("pairing-url-unavailable");
  const pairingPINCode = document.getElementById("pairing-pin");
  const pairingQRBox = document.getElementById("pairing-qr-box");
  const pairingQRImg = document.getElementById("pairing-qr");
  const pairingRemainingEl = document.getElementById("pairing-remaining");
  const pairingAttemptsEl = document.getElementById("pairing-attempts");

  let currentLANPort = pluginCard ? Number(pluginCard.getAttribute("data-lan-port") || "8765") : 8765;
  let watchedSessionID = pluginCard ? Number(pluginCard.getAttribute("data-pairing-session-id") || "0") : 0;
  let pairingRemainingSec = pluginCard ? Number(pluginCard.getAttribute("data-pairing-remaining") || "0") : 0;
  let pairingCountdownTimer = null;
  let pairingPollTimer = null;
  // The dialog is open exactly while a transfer is active: true once showModal() has run.
  let pairingDialogIsModal = false;
  let pairingCancelInFlight = false;
  const canShowModal = Boolean(pairingDialog && typeof pairingDialog.showModal === "function");

  const helpLink = document.getElementById("help-link");
  const helpBtn = document.getElementById("help-btn");
  const helpDialog = document.getElementById("help-dialog");
  const helpCloseBtn = document.getElementById("help-close-btn");

  const exitForm = document.getElementById("exit-form");
  const exitDialog = document.getElementById("exit-dialog");
  const exitConfirmForm = document.getElementById("exit-confirm-form");
  const exitCancelBtn = document.getElementById("exit-cancel-btn");

  const copiedTimers = new WeakMap();

  let lastShortWarningVisible = Boolean(
    tokenWarningRegion && tokenWarningRegion.children.length > 0
  );

  // While the modal transfer dialog is open the rest of the page is inert, and screen readers
  // ignore its live region, so messages go to the dialog's own status region instead.
  function currentStatusRegion() {
    if (isPairingDialogShown() && pairingDialogStatus) {
      return pairingDialogStatus;
    }
    return statusRegion;
  }

  // The open attribute is set both by showModal() and by the server-rendered no-JS fallback.
  function isPairingDialogShown() {
    return Boolean(pairingDialog && pairingDialog.hasAttribute("open"));
  }

  // Success messages go away by themselves, so an old one is not taken for the result of the last
  // action. Errors stay until the next message: they must not be missed.
  const successMessageMs = 10000;

  function clearStatus(region) {
    if (!region) return;
    region.textContent = "";
    if (region === statusRegion) {
      document.documentElement.style.scrollPaddingTop = "";
    }
  }

  function removeLater(region, message) {
    setTimeout(function () {
      // A newer message has its own timer.
      if (region.contains(message)) clearStatus(region);
    }, successMessageMs);
  }

  // The message stays at the top of the window while the page scrolls (see .status-region), so it
  // must not cover the focused element, now or when the focus moves up later.
  function keepFocusVisible(message) {
    const gap = 12;
    document.documentElement.style.scrollPaddingTop = message.offsetHeight + gap + "px";
    const focused = document.activeElement;
    if (!focused || focused === document.body) return;
    const box = focused.getBoundingClientRect();
    const banner = message.getBoundingClientRect();
    if (box.top < banner.bottom && box.bottom > banner.top) {
      window.scrollBy(0, box.top - banner.bottom - gap);
    }
  }

  function announceStatus(text, isError) {
    const region = currentStatusRegion();
    if (!region) return;
    clearStatus(region);
    const p = document.createElement("p");
    p.className = "status-banner " + (isError ? "status-error" : "status-ok");
    p.textContent = text;
    // Brief reflow ensures screen readers re-announce identical repeated messages (e.g. Copy twice).
    requestAnimationFrame(function () {
      region.replaceChildren(p);
      if (region === statusRegion) keepFocusVisible(p);
      if (!isError) removeLater(region, p);
    });
  }

  // A message that came with the page: it was in the address, so take it out there. Otherwise it
  // would come back with every reload.
  (function () {
    const message = statusRegion && statusRegion.querySelector(".status-banner");
    if (message && message.classList.contains("status-ok")) {
      removeLater(statusRegion, message);
    }
    const url = new URL(window.location.href);
    if (url.searchParams.has("status") || url.searchParams.has("error")) {
      url.searchParams.delete("status");
      url.searchParams.delete("error");
      window.history.replaceState(null, "", url.toString());
    }
  })();

  const settingsFields = { lan_port: "lan-port", token: "token" };

  function clearFieldErrors() {
    Object.values(settingsFields).forEach(function (id) {
      const input = document.getElementById(id);
      const error = document.getElementById(id + "-error");
      if (input) input.removeAttribute("aria-invalid");
      if (error) {
        error.textContent = "";
        error.hidden = true;
      }
    });
  }

  // Shows the error next to its field and moves the focus there. Screen readers then read it as
  // the description of the field, so the message at the top is only needed when the focus was
  // in the field already and does not move.
  function showFieldError(name, text) {
    const input = document.getElementById(settingsFields[name] || "");
    const error = input && document.getElementById(input.id + "-error");
    if (!error) return false;
    error.textContent = text;
    error.hidden = false;
    input.setAttribute("aria-invalid", "true");
    if (document.activeElement === input) return false;
    clearStatus(statusRegion);
    input.focus();
    return true;
  }

  // A button that waits for an answer is only marked, not disabled: the browser takes the focus
  // away from a disabled button, and screen reader users would lose their place on the page.
  function isBusy(btn) {
    return Boolean(btn && btn.classList.contains("is-busy"));
  }

  function setBusy(btn, busy) {
    if (btn) btn.classList.toggle("is-busy", busy);
  }

  function openModalDialog() {
    if (pairingDialogIsModal) return pairingDialog;
    if (helpDialog && helpDialog.open && helpDialog.classList.contains("is-modal")) return helpDialog;
    if (exitDialog && exitDialog.open) return exitDialog;
    return null;
  }

  // showModal() blocks the page behind the dialog, but Tab still leaves for the browser's own
  // toolbar after the last element. Keep it going round inside the dialog instead.
  document.addEventListener("keydown", function (event) {
    if (event.key !== "Tab" || event.ctrlKey || event.altKey || event.metaKey) return;
    const dialog = openModalDialog();
    if (!dialog) return;
    const items = Array.from(
      dialog.querySelectorAll("a[href], button, input, select, textarea, summary, [tabindex]")
    ).filter(function (el) {
      return !el.disabled && el.tabIndex >= 0 && el.getClientRects().length > 0;
    });
    if (items.length === 0) {
      event.preventDefault();
      return;
    }
    const index = items.indexOf(document.activeElement);
    const last = items.length - 1;
    if (event.shiftKey && index <= 0) {
      event.preventDefault();
      items[last].focus();
    } else if (!event.shiftKey && (index === -1 || index === last)) {
      event.preventDefault();
      items[0].focus();
    }
  });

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
    const shouldWarn = runeCount > 0 && runeCount < 16;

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
    } else if (kind === "log") {
      announceStatus(msg.copiedLog || "Copied", false);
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
      if (isBusy(regenerateBtn)) return;
      setBusy(regenerateBtn, true);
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
        setBusy(regenerateBtn, false);
      }
    });
  }

  // Shows the settings in use: some may have been changed in another tab or in Windows. The hidden
  // was_ fields get the same values, so the next save again sends only what the user changes.
  function showSettings(settings) {
    Object.keys(settings).forEach(function (name) {
      const field = form.elements[name];
      const was = form.elements["was_" + name];
      if (!field || !was) return;
      const value = settings[name];
      if (field.type === "checkbox") {
        field.checked = value;
        was.value = value ? field.value : "";
        return;
      }
      if (field.value !== value) field.value = value;
      was.value = value;
    });
    updateShortTokenWarning();
    setLANPort(settings.lan_port);
    updateSelectedPluginIPUI();
    if (exitForm) {
      exitForm.setAttribute("data-confirm", settings.confirm_exit ? "1" : "0");
    }
  }

  if (form && csrfInput) {
    form.addEventListener("submit", async function (event) {
      event.preventDefault();
      if (isBusy(saveBtn)) return;
      setBusy(saveBtn, true);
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
        clearFieldErrors();
        if (!resp.ok || !data.ok) {
          const text = data.message || msg.saveFailed || "Error";
          if (!showFieldError(data.field, text)) announceStatus(text, true);
          return;
        }
        showSettings(data.settings);
        if (data.pairing_closed) {
          hidePairing();
        }
        if (data.reload) {
          const url = new URL(window.location.href);
          url.searchParams.delete("status");
          url.searchParams.delete("error");
          url.searchParams.set(data.autostart_failed ? "error" : "status", data.message || "");
          // Keep the address chosen for the plugin.
          const ip = getSelectedPluginIP();
          if (ip) url.searchParams.set("ip", ip);
          window.location.assign(url.toString());
          return;
        }
        announceStatus(data.message || "", Boolean(data.autostart_failed));
      } catch (_) {
        announceStatus(msg.requestFailed || "Error", true);
      } finally {
        setBusy(saveBtn, false);
      }
    });
  }

  // The firewall command in the help contains the LAN port, which can change without a reload.
  function setLANPort(port) {
    currentLANPort = Number(port);
    document.querySelectorAll(".help-lan-port").forEach(function (el) {
      el.textContent = String(currentLANPort);
    });
  }

  function closeHelpDialog() {
    if (helpDialog && helpDialog.classList.contains("is-modal") && helpDialog.open) {
      helpDialog.close();
    }
  }

  function closeExitDialog() {
    if (exitDialog && exitDialog.open) {
      exitDialog.close();
    }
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
    if (isPairingDialogShown() && ip && pairingURLCode && pairingURLRow) {
      const phoneURL = "http://" + ip + ":" + currentLANPort;
      pairingURLCode.textContent = phoneURL;
      pairingURLRow.hidden = false;
      if (pairingURLUnavailable) pairingURLUnavailable.hidden = true;
      if (pairingDescURL) pairingDescURL.textContent = phoneURL;
      setPairingQR(pairingQRURL(ip, watchedSessionID));
    }
  }

  function pairingQRURL(ip, sessionID) {
    if (!ip || !sessionID) return "";
    return "/api/pairing/qr.svg?ip=" + encodeURIComponent(ip) + "&session=" + encodeURIComponent(String(sessionID));
  }

  // Shows the QR code image for src, or hides it when src is empty (no LAN IP or no transfer).
  // The image is only reloaded when its address changes, not on every status poll.
  function setPairingQR(src) {
    if (!pairingQRBox || !pairingQRImg) return;
    if (!src) {
      pairingQRBox.hidden = true;
      pairingQRImg.removeAttribute("src");
      return;
    }
    if (pairingQRImg.getAttribute("src") !== src) {
      pairingQRImg.setAttribute("src", src);
    }
    pairingQRBox.hidden = false;
  }

  function openPairingDialog() {
    if (!pairingDialog) return;
    if (canShowModal) {
      if (pairingDialogIsModal) return;
      // Never stack the two windows. Closing the help first also returns the focus to the page,
      // so the transfer dialog does not remember a place inside the closed help.
      closeHelpDialog();
      closeExitDialog();
      if (pairingDialog.open) {
        // Server-rendered in-place fallback (page loaded during a transfer): reopen it as a modal.
        pairingDialog.close();
      }
      // Focus moves to the first button inside; screen readers announce the dialog title and
      // its description (the steps, the address and the digit-by-digit code).
      pairingDialog.showModal();
      pairingDialogIsModal = true;
      return;
    }
    // Browsers without <dialog> support: show it in place, like the no-JS fallback.
    if (!isPairingDialogShown()) {
      pairingDialog.setAttribute("open", "");
      const firstButton = pairingDialog.querySelector("button");
      if (firstButton) firstButton.focus();
    }
  }

  function closePairingDialog() {
    pairingDialogIsModal = false;
    if (!isPairingDialogShown()) return;
    if (typeof pairingDialog.close === "function") {
      pairingDialog.close();
    } else {
      pairingDialog.removeAttribute("open");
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

  function hidePairing() {
    stopPairingTimers();
    // Reset before closing: the dialog's close event then knows there is nothing to cancel.
    watchedSessionID = 0;
    pairingRemainingSec = 0;
    // Show the start button again before the dialog closes, so focus can return to it.
    if (pairingStartForm) {
      pairingStartForm.hidden = false;
    }
    closePairingDialog();
    if (pairingPINCode) {
      pairingPINCode.textContent = "";
      pairingPINCode.removeAttribute("aria-label");
    }
    if (pairingDescPIN) {
      pairingDescPIN.textContent = "";
    }
    setPairingQR("");
  }

  function applyPairingPayload(data) {
    if (!data || !data.status) return;
    // A status poll sent before a cancel request must not reopen the dialog.
    if (pairingCancelInFlight) return;
    if (data.lan_port) {
      setLANPort(data.lan_port);
    }

    const st = data.status;
    if (!st.active) {
      const wasWatching = watchedSessionID > 0 && st.session_id === watchedSessionID;
      hidePairing();
      if (wasWatching && data.outcome_message) {
        if (pairingStartBtn) {
          pairingStartBtn.focus();
        }
        announceStatus(data.outcome_message, Boolean(data.outcome_is_error));
      }
      return;
    }

    const sessionID = Number(st.session_id || 0);
    if (sessionID !== watchedSessionID) {
      // A new transfer: drop messages left over from the previous one.
      clearStatus(pairingDialogStatus);
      clearStatus(statusRegion);
    }
    watchedSessionID = sessionID;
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
    if (pairingDescURL) {
      pairingDescURL.textContent = data.url || data.url_unavailable || "";
    }
    setPairingQR(data.qr_url || "");
    if (pairingPINCode) {
      pairingPINCode.textContent = st.pin || "";
      if (data.pin_aria) {
        pairingPINCode.setAttribute("aria-label", data.pin_aria);
      }
    }
    if (pairingDescPIN) {
      pairingDescPIN.textContent = data.pin_aria || "";
    }
    if (pairingRemainingEl) {
      pairingRemainingEl.textContent = formatMMSS(pairingRemainingSec);
    }
    if (pairingAttemptsEl) {
      pairingAttemptsEl.textContent = String(st.attempts_remaining);
    }
    // Open first, so the dialog remembers the start button and returns focus to it on close.
    openPairingDialog();
    if (pairingStartForm) {
      // Starting again during a transfer would silently replace the code: cancel first.
      pairingStartForm.hidden = true;
    }
    startPairingTimers();
  }

  async function cancelPairing(reopenOnFailure) {
    if (pairingCancelInFlight || !csrfInput) return;
    pairingCancelInFlight = true;
    let data = null;
    let failure = "";
    let answered = false;
    try {
      const resp = await fetch("/api/pairing/cancel", {
        method: "POST",
        headers: {
          Accept: "application/json",
          "X-CSRF-Token": csrfInput.value,
        },
      });
      answered = true;
      data = await resp.json();
      if (!resp.ok || !data.ok) {
        failure = data.message || msg.requestFailed || "Error";
      }
    } catch (_) {
      failure = msg.requestFailed || "Error";
    } finally {
      pairingCancelInFlight = false;
    }

    if (failure && answered) {
      // The code may still work on the phone: keep the dialog open and show the error inside it.
      if (reopenOnFailure && watchedSessionID > 0) {
        openPairingDialog();
      }
      announceStatus(failure, true);
      return;
    }
    hidePairing();
    if (pairingStartBtn) {
      pairingStartBtn.focus();
    }
    // Without an answer FlyClip is not running any more, and the transfer ended with it.
    announceStatus(failure || (data && data.message) || "", Boolean(failure));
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
    pluginIPSelect.addEventListener("change", function () {
      updateSelectedPluginIPUI();
      const url = new URL(window.location.href);
      if (url.searchParams.has("ip")) {
        // A reload must not bring back the address chosen before.
        url.searchParams.set("ip", getSelectedPluginIP());
        window.history.replaceState(null, "", url.toString());
      }
    });
  }

  if (pairingStartForm && csrfInput) {
    pairingStartForm.addEventListener("submit", async function (event) {
      event.preventDefault();
      if (isBusy(pairingStartBtn)) return;
      setBusy(pairingStartBtn, true);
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
        // The modal dialog announces its title, the address and the code by itself.
        if (!pairingDialogIsModal) {
          announceStatus(data.message || "", false);
        }
      } catch (_) {
        announceStatus(msg.requestFailed || "Error", true);
      } finally {
        setBusy(pairingStartBtn, false);
      }
    });
  }

  if (pairingCancelForm && csrfInput) {
    pairingCancelForm.addEventListener("submit", function (event) {
      event.preventDefault();
      cancelPairing(false);
    });
  }

  if (pairingDialog && canShowModal) {
    pairingDialog.addEventListener("close", function () {
      if (pairingDialog.hasAttribute("open")) {
        return; // Reopened right away as a modal (see openPairingDialog).
      }
      pairingDialogIsModal = false;
      if (watchedSessionID > 0) {
        // Escape closed the dialog while the code still works: cancel the transfer as well,
        // so the dialog is open exactly as long as the transfer is active.
        cancelPairing(true);
      }
    });
  }

  // The help is rendered open in the page. Turn it into a modal dialog behind the help button;
  // browsers without showModal() keep the in-place help and the link to it. This runs before the
  // transfer dialog below opens by itself.
  if (helpDialog && helpBtn && helpLink && helpCloseBtn && typeof helpDialog.showModal === "function") {
    helpDialog.close();
    helpDialog.classList.add("is-modal");
    // Browsers make a scrolling box a Tab stop of its own. The arrow keys scroll the help from
    // the close button as well, so one stop is enough.
    helpDialog.tabIndex = -1;
    helpCloseBtn.hidden = false;
    helpLink.hidden = true;
    helpBtn.hidden = false;
    helpBtn.addEventListener("click", function () {
      // Focus moves to the close button at the top; on close the browser returns it to helpBtn.
      helpDialog.showModal();
      helpDialog.scrollTop = 0;
    });
    helpCloseBtn.addEventListener("click", closeHelpDialog);
  }

  if (pluginCard && pluginCard.getAttribute("data-pairing-active") === "1" && watchedSessionID > 0) {
    openPairingDialog();
    if (pairingStartForm) {
      pairingStartForm.hidden = true;
    }
    startPairingTimers();
  }

  // Exit. The forms are sent as usual, so the answer replaces this page: the browser keeps it and
  // screen readers read it although FlyClip is gone. Here only the question becomes a dialog.
  if (exitForm && exitConfirmForm && exitDialog && exitCancelBtn) {
    let exitSent = false;
    // A second click would start a new request, which would find FlyClip closed and show a
    // browser error instead of the answer to the first one.
    const sendExitOnce = function (event) {
      if (exitSent) {
        event.preventDefault();
        return;
      }
      exitSent = true;
    };
    exitForm.addEventListener("submit", function (event) {
      if (exitForm.getAttribute("data-confirm") === "1" && typeof exitDialog.showModal === "function") {
        event.preventDefault();
        // On close the browser returns the focus to the exit button.
        if (!exitDialog.open) exitDialog.showModal();
        return;
      }
      sendExitOnce(event);
    });
    exitConfirmForm.addEventListener("submit", sendExitOnce);
    exitCancelBtn.addEventListener("click", closeExitDialog);
    // Back from the confirmation page can restore this page as it was left.
    window.addEventListener("pageshow", function () {
      exitSent = false;
    });
  }

  // Activity Log page (/log): in-place filter & refresh that preserves keyboard/screen-reader focus.
  const logFilterForm = document.getElementById("log-filter-form");
  const errorsOnlyCheckbox = document.getElementById("errors-only");
  const logRefreshBtn = document.getElementById("log-refresh-btn");
  const logCopyBtn = document.getElementById("log-copy-btn");
  const logOutput = document.getElementById("log-output");
  const logEmpty = document.getElementById("log-empty");
  const logCount = document.getElementById("log-count");
  const logVerboseBadge = document.getElementById("log-verbose-badge");
  const openLogFolderForm = document.getElementById("open-log-folder-form");
  const openLogFolderBtn = document.getElementById("open-log-folder-btn");
  const openFolderErrorsInput = document.getElementById("open-folder-errors-input");

  async function refreshLogView(announce) {
    if (!logFilterForm || !errorsOnlyCheckbox) return;
    if (isBusy(logRefreshBtn)) return;
    const errorsOnly = errorsOnlyCheckbox.checked;
    setBusy(logRefreshBtn, true);
    try {
      const qs = errorsOnly ? "?errors=1" : "";
      const resp = await fetch("/api/log" + qs, {
        headers: { Accept: "application/json" },
      });
      const data = await resp.json();
      if (!resp.ok || !data.ok) {
        announceStatus(data.message || msg.requestFailed || "Error", true);
        return;
      }

      const hasEntries = Array.isArray(data.entries) && data.entries.length > 0;
      if (logOutput) {
        logOutput.textContent = data.log_text || "";
        logOutput.hidden = !hasEntries;
      }
      if (logEmpty) {
        logEmpty.textContent = data.empty_message || "";
        logEmpty.hidden = hasEntries;
      }
      if (logCount) {
        logCount.textContent = data.count_summary || "";
        logCount.hidden = !hasEntries;
      }
      if (logCopyBtn) {
        logCopyBtn.disabled = !hasEntries;
      }
      if (openFolderErrorsInput) {
        openFolderErrorsInput.value = errorsOnly ? "1" : "";
      }
      if (logVerboseBadge) {
        const labelOn = logVerboseBadge.getAttribute("data-label-on") || "";
        const labelOff = logVerboseBadge.getAttribute("data-label-off") || "";
        logVerboseBadge.textContent = data.verbose_enabled ? labelOn : labelOff;
        logVerboseBadge.classList.toggle("pill-version", Boolean(data.verbose_enabled));
      }

      if (window.history && typeof window.history.replaceState === "function") {
        window.history.replaceState(null, "", "/log" + qs);
      }

      // Clear any stale action banner when refreshing; #log-summary-region (role=status)
      // announces the updated entry count or empty-state text without duplicating a banner.
      if (announce) clearStatus(statusRegion);
    } catch (_) {
      announceStatus(msg.requestFailed || "Error", true);
    } finally {
      setBusy(logRefreshBtn, false);
    }
    // The filter was switched while the answer was on its way: show what is selected now.
    if (errorsOnlyCheckbox.checked !== errorsOnly) {
      refreshLogView(announce);
    }
  }

  if (logFilterForm && errorsOnlyCheckbox) {
    errorsOnlyCheckbox.addEventListener("change", function () {
      refreshLogView(true);
    });
    logFilterForm.addEventListener("submit", function (event) {
      event.preventDefault();
      refreshLogView(true);
    });
  }

  if (openLogFolderForm && csrfInput) {
    openLogFolderForm.addEventListener("submit", async function (event) {
      event.preventDefault();
      if (isBusy(openLogFolderBtn)) return;
      setBusy(openLogFolderBtn, true);
      try {
        const body = new URLSearchParams(new FormData(openLogFolderForm));
        const resp = await fetch(openLogFolderForm.action, {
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
          announceStatus(data.message || msg.openFolderFailed || msg.requestFailed || "Error", true);
          return;
        }
        announceStatus(data.message || "", false);
      } catch (_) {
        announceStatus(msg.requestFailed || "Error", true);
      } finally {
        setBusy(openLogFolderBtn, false);
      }
    });
  }
})();
