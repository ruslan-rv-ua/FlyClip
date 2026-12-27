// The messages about what was done, for the eyes and for screen readers.

import { dialogStatusRegion } from "./dialog.js";

const i18nNode = document.getElementById("i18n-data");

// The texts that the page needs before or without an answer of the server.
export const msg = i18nNode ? JSON.parse(i18nNode.textContent || "{}") : {};

// The live region of the page. An open window can have its own (see dialog.js).
export const statusRegion = document.getElementById("status-region");

// Success messages go away by themselves, so an old one is not taken for the result of the last
// action. Errors stay until the next message: they must not be missed.
const successMessageMs = 10000;

export function clearStatus(region) {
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

export function announceStatus(text, isError) {
  const region = dialogStatusRegion() || statusRegion;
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

// A message that came with the page. The server gives it only once, so its number in the address is
// of no more use.
export function adoptPageMessage() {
  const message = statusRegion && statusRegion.querySelector(".status-banner");
  if (message && message.classList.contains("status-ok")) {
    removeLater(statusRegion, message);
  }
  const url = new URL(window.location.href);
  if (url.searchParams.has("message")) {
    url.searchParams.delete("message");
    window.history.replaceState(null, "", url.toString());
  }
}
