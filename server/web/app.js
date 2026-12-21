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
})();
