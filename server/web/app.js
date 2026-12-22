// What the settings page and the activity log page do. A window is in dialog.js, a button that asks the
// server in action.js, a message in messages.js.

import { announceAnswer, askServer, runAction } from "./action.js";
import { createDialog } from "./dialog.js";
import { adoptPageMessage, announceStatus, clearStatus, msg, statusRegion } from "./messages.js";

const form = document.getElementById("settings-form");
const tokenInput = document.getElementById("token");
const tokenWarningRegion = document.getElementById("token-warning-region");
const regenerateBtn = document.getElementById("regenerate-token-btn");
const csrfInput = document.getElementById("csrf-token");
const saveBtn = document.getElementById("save-btn");

const pluginCard = document.querySelector(".card-plugin");
const pluginIPSelect = document.getElementById("plugin-ip");
const pairingStartBtn = document.getElementById("pairing-start-btn");
const pairingCancelForm = document.getElementById("pairing-cancel-form");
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
let pairingCancelInFlight = false;

// Open exactly while a transfer is active.
const pairingDialog = createDialog(document.getElementById("pairing-dialog"), {
  statusRegion: document.getElementById("pairing-dialog-status"),
  onClose: function () {
    if (watchedSessionID > 0) {
      // Escape closed the dialog while the code still works: cancel the transfer as well.
      cancelPairing(true);
    }
  },
});

const helpLink = document.getElementById("help-link");
const helpBtn = document.getElementById("help-btn");
const helpDialog = createDialog(document.getElementById("help-dialog"));
const helpCloseBtn = document.getElementById("help-close-btn");

const exitForm = document.getElementById("exit-form");
const exitDialog = createDialog(document.getElementById("exit-dialog"));
const exitConfirmForm = document.getElementById("exit-confirm-form");
const exitCancelBtn = document.getElementById("exit-cancel-btn");

const copiedTimers = new WeakMap();

let lastShortWarningVisible = Boolean(
  tokenWarningRegion && tokenWarningRegion.children.length > 0
);

adoptPageMessage();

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
  regenerateBtn.addEventListener("click", function (event) {
    event.preventDefault();
    runAction(regenerateBtn, regenerateBtn.formAction, { csrf_token: csrfInput.value }, function (answer) {
      if (answer.ok) {
        tokenInput.value = answer.token;
        updateShortTokenWarning();
      }
    });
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

if (form) {
  form.addEventListener("submit", function (event) {
    event.preventDefault();
    runAction(saveBtn, form.action, new FormData(form), function (answer) {
      if (!answer.noAnswer) clearFieldErrors();
      if (!answer.ok) return showFieldError(answer.field, answer.message);
      showSettings(answer.settings);
      if (answer.pairing_closed) {
        hidePairing();
      }
      if (!answer.reload) return false;
      // The page in the new language shows the message.
      window.location.assign(answer.reload);
      return true;
    });
  });
}

// The firewall command in the help contains the LAN port, which can change without a reload.
function setLANPort(port) {
  currentLANPort = Number(port);
  document.querySelectorAll(".help-lan-port").forEach(function (el) {
    el.textContent = String(currentLANPort);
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
  // Every form sends the address along, so the page still has it if it is loaded again.
  document.querySelectorAll('input[type="hidden"][name="ip"]').forEach(function (input) {
    input.value = ip;
  });
  if (pairingDialog && pairingDialog.isShown() && ip && pairingURLCode && pairingURLRow) {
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
  if (pairingStartBtn) {
    pairingStartBtn.hidden = false;
  }
  if (pairingDialog) pairingDialog.close();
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
  if (!pairingDialog || !data.status) return;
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
    clearStatus(pairingDialog.statusRegion);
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
  pairingDialog.open();
  if (pairingStartBtn) {
    // Starting again during a transfer would silently replace the code: cancel first.
    pairingStartBtn.hidden = true;
  }
  startPairingTimers();
}

async function cancelPairing(reopenOnFailure) {
  if (pairingCancelInFlight || !pairingCancelForm) return;
  pairingCancelInFlight = true;
  const answer = await askServer(pairingCancelForm.action, new FormData(pairingCancelForm));
  pairingCancelInFlight = false;

  if (!answer.ok && !answer.noAnswer) {
    // The code may still work on the phone: keep the dialog open and show the error inside it.
    if (reopenOnFailure && watchedSessionID > 0) {
      pairingDialog.open();
    }
    announceAnswer(answer);
    return;
  }
  hidePairing();
  if (pairingStartBtn) {
    pairingStartBtn.focus();
  }
  // Without an answer FlyClip is not running any more, and the transfer ended with it.
  announceAnswer(answer);
}

async function pollPairingStatus() {
  const ip = getSelectedPluginIP();
  const data = await askServer("/api/pairing/status" + (ip ? "?ip=" + encodeURIComponent(ip) : ""));
  // Without an answer the next tick asks again.
  if (data.ok) applyPairingPayload(data);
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
    // A reload must keep the choice.
    const url = new URL(window.location.href);
    url.searchParams.set("ip", getSelectedPluginIP());
    window.history.replaceState(null, "", url.toString());
  });
}

if (pairingStartBtn && csrfInput) {
  // The form of this button downloads the plugin, so the button is handled on its own.
  pairingStartBtn.addEventListener("click", function (event) {
    event.preventDefault();
    const fields = { csrf_token: csrfInput.value, ip: getSelectedPluginIP() };
    runAction(pairingStartBtn, pairingStartBtn.formAction, fields, function (answer) {
      if (!answer.ok) return false;
      applyPairingPayload(answer);
      // The modal dialog announces its title, the address and the code by itself.
      return Boolean(pairingDialog && pairingDialog.isModal());
    });
  });
}

if (pairingCancelForm) {
  pairingCancelForm.addEventListener("submit", function (event) {
    event.preventDefault();
    cancelPairing(false);
  });
}

// The help is rendered open in the page. Turn it into a modal dialog behind the help button;
// browsers without showModal() keep the in-place help and the link to it. This runs before the
// transfer dialog below opens by itself.
if (helpDialog && helpBtn && helpLink && helpCloseBtn && helpDialog.canBeModal) {
  helpDialog.close();
  helpDialog.element.classList.add("is-modal");
  // Browsers make a scrolling box a Tab stop of its own. The arrow keys scroll the help from
  // the close button as well, so one stop is enough.
  helpDialog.element.tabIndex = -1;
  helpCloseBtn.hidden = false;
  helpLink.hidden = true;
  helpBtn.hidden = false;
  helpBtn.addEventListener("click", function () {
    helpDialog.open();
    helpDialog.element.scrollTop = 0;
  });
  helpCloseBtn.addEventListener("click", helpDialog.close);
}

if (pairingDialog && pluginCard && pluginCard.getAttribute("data-pairing-active") === "1" && watchedSessionID > 0) {
  pairingDialog.open();
  if (pairingStartBtn) {
    pairingStartBtn.hidden = true;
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
    if (exitForm.getAttribute("data-confirm") === "1" && exitDialog.canBeModal) {
      event.preventDefault();
      exitDialog.open();
      return;
    }
    sendExitOnce(event);
  });
  exitConfirmForm.addEventListener("submit", sendExitOnce);
  exitCancelBtn.addEventListener("click", exitDialog.close);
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

async function refreshLogView() {
  const errorsOnly = errorsOnlyCheckbox.checked;
  const qs = errorsOnly ? "?errors=1" : "";
  await runAction(logRefreshBtn, "/api/log" + qs, null, function (data) {
    if (!data.ok) return false;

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

    window.history.replaceState(null, "", "/log" + qs);

    // Clear any stale action banner when refreshing; #log-summary-region (role=status)
    // announces the updated entry count or empty-state text without duplicating a banner.
    clearStatus(statusRegion);
    return true;
  });
  // The filter was switched while the answer was on its way: show what is selected now.
  if (errorsOnlyCheckbox.checked !== errorsOnly) {
    refreshLogView();
  }
}

if (logFilterForm && errorsOnlyCheckbox) {
  errorsOnlyCheckbox.addEventListener("change", refreshLogView);
  logFilterForm.addEventListener("submit", function (event) {
    event.preventDefault();
    refreshLogView();
  });
}

if (openLogFolderForm) {
  openLogFolderForm.addEventListener("submit", function (event) {
    event.preventDefault();
    runAction(openLogFolderBtn, openLogFolderForm.action, new FormData(openLogFolderForm));
  });
}
