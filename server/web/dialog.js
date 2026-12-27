// A window of the page: how it opens and closes, where the focus and Tab go, and which live region
// gets the messages while it is open.

const dialogs = [];

const focusable = "a[href], button, input, select, textarea, summary, [tabindex]";

// Returns the window for a <dialog> element, or null if this page does not have it.
//   statusRegion: the live region inside the window, if it has one;
//   onClose: runs after the window has closed, also with Escape.
export function createDialog(element, options) {
  if (!element) return null;
  const canBeModal = typeof element.showModal === "function";
  // Open over the page. The element can also be open in place, as it is without JavaScript.
  let isModal = false;

  const dialog = {
    element: element,
    canBeModal: canBeModal,
    statusRegion: (options && options.statusRegion) || null,

    isModal: function () {
      return isModal;
    },

    // Over the page or in place.
    isShown: function () {
      return element.hasAttribute("open");
    },

    // The browser moves the focus to the first button inside, and screen readers announce the title and
    // the description. On close it returns the focus to the button that had it before.
    open: function () {
      if (isModal) return;
      if (!canBeModal) {
        // Browsers without <dialog> support: show it in place, like the no-JS fallback.
        if (dialog.isShown()) return;
        element.setAttribute("open", "");
        const firstButton = element.querySelector("button");
        if (firstButton) firstButton.focus();
        return;
      }
      // Never stack two windows. Closing the other one first also returns the focus to the page, so
      // this one does not remember a place inside a closed window.
      dialogs.forEach(function (other) {
        if (other.isModal()) other.close();
      });
      // Open in place: showModal() needs it closed.
      if (element.open) element.close();
      element.showModal();
      isModal = true;
    },

    close: function () {
      isModal = false;
      if (!dialog.isShown()) return;
      if (typeof element.close === "function") {
        element.close();
      } else {
        element.removeAttribute("open");
      }
    },
  };

  element.addEventListener("close", function () {
    if (dialog.isShown()) return; // Opened again right away.
    isModal = false;
    if (options && options.onClose) options.onClose();
  });

  dialogs.push(dialog);
  return dialog;
}

// While a window is open the rest of the page is inert, and screen readers ignore its live region, so
// messages go to the region of the window instead. Returns null if there is none.
export function dialogStatusRegion() {
  const dialog = dialogs.find(function (dialog) {
    return dialog.statusRegion && dialog.isShown();
  });
  return dialog ? dialog.statusRegion : null;
}

// showModal() blocks the page behind the window, but Tab still leaves for the browser's own toolbar
// after the last element. Keep it going round inside the window instead.
document.addEventListener("keydown", function (event) {
  if (event.key !== "Tab" || event.ctrlKey || event.altKey || event.metaKey) return;
  const dialog = dialogs.find(function (dialog) {
    return dialog.isModal();
  });
  if (!dialog) return;
  const items = Array.from(dialog.element.querySelectorAll(focusable)).filter(function (el) {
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
