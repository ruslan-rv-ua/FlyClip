// Runs inside the pages of the Web UI, only in TestWebUIInBrowser (webui_browser_test.go), before the
// page's own scripts. Each case gets a freshly loaded page and a fresh server, sends its result to the
// test and goes on to the next case.
//
// The Tab key is an event made here, so this checks what the page does with it, not how the browser
// moves the focus between two elements in the middle of a window.
(function () {
  "use strict";

  const $ = function (id) {
    return document.getElementById(id);
  };

  // ---- Time. Long timers and all intervals only run in passTime().

  const realSetTimeout = window.setTimeout.bind(window);
  const realClearTimeout = window.clearTimeout.bind(window);
  const timers = new Map();
  let now = 0;
  let nextTimer = 1000000;

  function addTimer(run, ms, every) {
    nextTimer += 1;
    timers.set(nextTimer, { run: run, at: now + ms, every: every });
    return nextTimer;
  }
  window.setTimeout = function (run, ms) {
    return ms >= 1000 ? addTimer(run, ms, 0) : realSetTimeout(run, ms);
  };
  window.setInterval = function (run, ms) {
    return addTimer(run, ms, ms);
  };
  window.clearTimeout = window.clearInterval = function (id) {
    if (!timers.delete(id)) realClearTimeout(id);
  };

  function passTime(ms) {
    const end = now + ms;
    for (;;) {
      let next = null;
      timers.forEach(function (timer, id) {
        if (timer.at <= end && (!next || timer.at < timers.get(next).at)) next = id;
      });
      if (!next) break;
      const timer = timers.get(next);
      now = timer.at;
      if (timer.every) timer.at += timer.every;
      else timers.delete(next);
      timer.run();
    }
    now = end;
  }

  // ---- Requests. They go to the real server, which refuses or drops them if a case asks for it.

  const realFetch = window.fetch.bind(window);
  let requests = [];
  let answerWith = "real"; // or "error" or "lost"
  let gate = null;

  window.fetch = async function (path, options) {
    options = options || {};
    requests.push(new URL(path, window.location.href).pathname);
    const mode = answerWith;
    if (gate) await gate.promise;
    const headers = Object.assign({ "X-Test-Answer": mode }, options.headers);
    return realFetch(path, Object.assign({}, options, { headers: headers }));
  };

  // Answers wait until the returned function is called.
  function holdAnswers() {
    const held = {};
    held.promise = new Promise(function (resolve) {
      held.release = resolve;
    });
    gate = held;
    return function () {
      gate = null;
      held.release();
    };
  }

  // The tests must not touch the clipboard of the computer.
  Object.defineProperty(navigator, "clipboard", {
    value: { writeText: async function () {} },
  });

  // ---- Checks.

  const problems = [];
  window.addEventListener("error", function (event) {
    problems.push("script error: " + event.message);
  });
  window.addEventListener("unhandledrejection", function (event) {
    problems.push("unhandled rejection: " + event.reason);
  });
  document.addEventListener("securitypolicyviolation", function (event) {
    problems.push("blocked by the Content-Security-Policy: " + event.blockedURI);
  });

  function check(ok, what) {
    if (!ok) throw new Error(what);
  }

  function name(el) {
    return el ? el.id || el.outerHTML.slice(0, 80) : "nothing";
  }

  function checkFocus(el, when) {
    check(document.activeElement === el, when + ": the focus is on " + name(document.activeElement) + ", not on " + name(el));
  }

  function checkRequests(paths, when) {
    check(requests.join() === paths.join(), when + ": requests " + requests.join() + ", want " + paths.join());
  }

  function pause(ms) {
    return new Promise(function (resolve) {
      realSetTimeout(resolve, ms);
    });
  }

  async function until(condition, what) {
    for (let i = 0; i < 1000; i += 1) {
      if (condition()) return;
      await pause(5);
    }
    throw new Error("waited in vain: " + what);
  }

  // Lets everything run that needs no answer from the server.
  async function settle() {
    for (let i = 0; i < 2; i += 1) {
      await new Promise(requestAnimationFrame);
      await pause(0);
    }
  }

  function press(btn) {
    btn.focus();
    btn.click();
  }

  // Returns whether the page handled the key itself.
  function pressTab(shift) {
    return !(document.activeElement || document.body).dispatchEvent(
      new KeyboardEvent("keydown", { key: "Tab", shiftKey: shift, bubbles: true, cancelable: true })
    );
  }

  const requestFailed = function () {
    return JSON.parse($("i18n-data").textContent).requestFailed;
  };

  const banner = function (region) {
    return region.querySelector(".status-banner");
  };

  async function untilBanner(region, isError, when) {
    await until(function () {
      return banner(region);
    }, when + ": a message");
    const message = banner(region);
    check(message.textContent.trim() !== "", when + ": the message is empty");
    check(message.classList.contains("status-error") === isError, when + ": the message is " + message.className);
    check(message.classList.contains("status-ok") !== isError, when + ": the message is " + message.className);
    return message;
  }

  function checkOpen(dialog, when) {
    check(dialog.matches(":modal"), when + ": the window is not open over the page");
    check(dialog.contains(document.activeElement), when + ": the focus is outside of the window, on " + name(document.activeElement));
  }

  // Tab goes round inside the window. first and last are its first and last element, middle is another.
  function checkTabCircle(dialog, first, last, middle) {
    last.focus();
    check(pressTab(false), "Tab on the last element leaves the window");
    checkFocus(first, "Tab on the last element");
    check(pressTab(true), "Shift+Tab on the first element leaves the window");
    checkFocus(last, "Shift+Tab on the first element");
    if (middle) {
      middle.focus();
      check(!pressTab(false) && !pressTab(true), "Tab in the middle of the window is not left to the browser");
      checkFocus(middle, "Tab in the middle");
    }
    document.activeElement.blur();
    check(pressTab(false), "Tab without a focus leaves the window");
    checkFocus(first, "Tab without a focus");
  }

  function checkTabIsFree(when) {
    check(!pressTab(false) && !pressTab(true), when + ": the page still handles Tab");
  }

  // ---- The windows.

  const startBtn = () => $("pairing-start-btn");
  const transfer = () => $("pairing-dialog");
  const transferRegion = () => $("pairing-dialog-status");
  const pageRegion = () => $("status-region");

  async function openTransfer() {
    press(startBtn());
    await until(function () {
      return transfer().open;
    }, "the transfer window");
    checkOpen(transfer(), "started");
    requests = [];
  }

  async function untilTransferCloses(when) {
    await until(function () {
      return !transfer().open;
    }, when + ": the transfer window closes");
    checkFocus(startBtn(), when);
    check(!startBtn().hidden, when + ": the start button is hidden");
    checkTabIsFree(when);
  }

  async function checkTransferStaysOpen(when) {
    await settle();
    checkOpen(transfer(), when);
  }

  // As in browsers that have no windows over the page.
  function withoutModalWindows() {
    delete HTMLDialogElement.prototype.showModal;
  }

  const cases = [
    {
      name: "help window",
      page: "/",
      run: async function () {
        const dialog = $("help-dialog");
        const close = $("help-close-btn");
        check(!dialog.open, "the help is open at the start");
        checkTabIsFree("no window");
        for (const way of ["button", "Escape"]) {
          press($("help-btn"));
          checkOpen(dialog, "opened");
          checkFocus(close, "opened");
          check(dialog.scrollTop === 0, "the help does not start at the top");
          checkTabCircle(dialog, close, close);
          // Escape closes a window like close() does.
          if (way === "button") close.click();
          else dialog.close();
          check(!dialog.open, way + ": the help is still open");
          checkFocus($("help-btn"), "closed with " + way);
          await settle();
          checkTabIsFree("closed with " + way);
        }
        checkRequests([], "the help");
      },
    },
    {
      name: "exit window",
      page: "/",
      run: async function () {
        const dialog = $("exit-dialog");
        const sent = [];
        document.addEventListener("submit", function (event) {
          if (!event.defaultPrevented) sent.push(event.target.id);
          event.preventDefault();
        });
        for (const way of ["button", "Escape"]) {
          press($("exit-btn"));
          checkOpen(dialog, "opened");
          checkFocus($("exit-cancel-btn"), "opened");
          checkTabCircle(dialog, $("exit-cancel-btn"), $("exit-confirm-btn"));
          if (way === "button") $("exit-cancel-btn").click();
          else dialog.close();
          check(!dialog.open, way + ": the window is still open");
          checkFocus($("exit-btn"), "closed with " + way);
          await settle();
          checkTabIsFree("closed with " + way);
        }
        check(sent.length === 0, "FlyClip was told to exit without a confirmation");
        press($("exit-btn"));
        press($("exit-confirm-btn"));
        press($("exit-confirm-btn"));
        check(sent.join() === "exit-confirm-form", "sent after two presses: " + sent.join());
      },
    },
    {
      name: "transfer window",
      page: "/",
      run: async function () {
        await openTransfer();
        const buttons = transfer().querySelectorAll("button");
        const cancel = $("pairing-cancel-btn");
        checkFocus(buttons[0], "opened");
        check(startBtn().hidden, "the start button can be pressed during a transfer");
        check(!banner(pageRegion()) && !banner(transferRegion()), "the window opens with a message as well");
        checkTabCircle(transfer(), buttons[0], cancel, buttons[1]);
        // Hidden elements are skipped.
        $("pairing-url-row").hidden = true;
        checkTabCircle(transfer(), buttons[1], cancel);
        $("pairing-url-row").hidden = false;

        press(buttons[1]);
        await untilBanner(transferRegion(), false, "copied");
        check(!banner(pageRegion()), "the message is on the page behind the window");
        checkFocus(buttons[1], "copied");
        passTime(10000);
        check(!banner(transferRegion()), "the message in the window stays");
        checkFocus(buttons[1], "the message went away");
      },
    },
    {
      name: "transfer cancelled with the button",
      page: "/",
      run: async function () {
        await openTransfer();
        const release = holdAnswers();
        press($("pairing-cancel-btn"));
        press($("pairing-cancel-btn"));
        checkRequests(["/pairing/cancel"], "two presses");
        release();
        await untilTransferCloses("cancelled");
        await untilBanner(pageRegion(), false, "cancelled");
        passTime(10000);
        check(!banner(pageRegion()), "the message stays");
        checkFocus(startBtn(), "the message went away");
      },
    },
    {
      name: "transfer cancelled with Escape",
      page: "/",
      run: async function () {
        await openTransfer();
        transfer().close();
        await untilBanner(pageRegion(), false, "cancelled");
        checkRequests(["/pairing/cancel"], "Escape");
        await untilTransferCloses("cancelled");
      },
    },
    {
      name: "transfer that cannot be cancelled",
      page: "/",
      run: async function () {
        await openTransfer();
        answerWith = "error";
        press($("pairing-cancel-btn"));
        const message = await untilBanner(transferRegion(), true, "button");
        await checkTransferStaysOpen("button");
        checkFocus($("pairing-cancel-btn"), "button");
        passTime(1500);
        check(message.isConnected, "the error went away");

        transfer().close();
        await until(function () {
          return banner(transferRegion()) !== message && banner(transferRegion());
        }, "Escape: a new message");
        await checkTransferStaysOpen("Escape");
        check(!banner(pageRegion()), "the message is on the page behind the window");
        checkTabCircle(transfer(), transfer().querySelector("button"), $("pairing-cancel-btn"));
      },
    },
    {
      name: "transfer cancelled without FlyClip",
      page: "/",
      run: async function () {
        for (const way of ["button", "Escape"]) {
          answerWith = "real";
          await openTransfer();
          answerWith = "lost";
          // A lost connection alone does not close the window.
          passTime(2000);
          checkRequests(["/api/pairing/status"], "after two seconds");
          await pause(50);
          await checkTransferStaysOpen("connection lost");
          if (way === "button") press($("pairing-cancel-btn"));
          else transfer().close();
          // Escape closes the window first, and the start button is shown again after the answer.
          const message = await untilBanner(pageRegion(), true, way);
          await untilTransferCloses(way);
          check(message.textContent === requestFailed(), "message: " + message.textContent);
          passTime(60000);
          check(message.isConnected, "the error went away");
          check(!transfer().open, way + ": the window came back");
        }
      },
    },
    {
      name: "transfer that ends by itself",
      page: "/",
      run: async function () {
        await openTransfer();
        await realFetch("/pairing/cancel", {
          method: "POST",
          body: new URLSearchParams({ csrf_token: $("csrf-token").value }),
        });
        passTime(2000);
        await untilTransferCloses("ended");
        await untilBanner(pageRegion(), false, "ended");
        checkRequests(["/api/pairing/status"], "ended");
        passTime(10000);
        checkRequests(["/api/pairing/status"], "the page still asks about the transfer");
      },
    },
    {
      name: "page loaded during a transfer",
      page: "/",
      setup: "transfer",
      run: async function () {
        checkOpen(transfer(), "loaded");
        check(startBtn().hidden, "the start button can be pressed during a transfer");
        await settle();
        checkRequests([], "loaded");
        checkTabCircle(transfer(), transfer().querySelector("button"), $("pairing-cancel-btn"));
        press($("pairing-cancel-btn"));
        await untilTransferCloses("cancelled");
        await untilBanner(pageRegion(), false, "cancelled");
      },
    },
    {
      name: "page behind the transfer window",
      page: "/",
      setup: "transfer",
      run: async function () {
        checkOpen(transfer(), "loaded");
        for (const id of ["plugin-ip", "lan-port", "save-btn"]) {
          $(id).focus();
          check(document.activeElement !== $(id), id + " can be used behind the window");
        }
      },
    },
    {
      name: "another address while the transfer is shown in place",
      page: "/",
      setup: "transfer",
      before: withoutModalWindows,
      run: async function () {
        const first = "192.168.1.42";
        const second = "10.0.0.5";
        const chooseAddress = function (ip) {
          $("plugin-ip").focus();
          $("plugin-ip").value = ip;
          $("plugin-ip").dispatchEvent(new Event("change", { bubbles: true }));
        };
        const shows = function (ip) {
          const url = "http://" + ip + ":8765";
          return (
            $("pairing-url").textContent === url &&
            $("pairing-desc-url").textContent === url &&
            $("pairing-qr").getAttribute("src").startsWith("/api/pairing/qr.svg?ip=" + ip + "&")
          );
        };
        check(transfer().open && !transfer().matches(":modal"), "the transfer is not shown in place");
        check(shows(first), "loaded: " + $("pairing-url").textContent);
        const code = $("pairing-desc-pin").textContent;

        chooseAddress(second);
        checkRequests(["/api/pairing/status"], "chosen");
        await until(() => shows(second), "the window shows the chosen address");
        check($("pairing-desc-pin").textContent === code, "the code has changed");
        checkFocus($("plugin-ip"), "chosen");

        // The answers can come in the wrong order.
        const releaseOld = holdAnswers();
        chooseAddress(first);
        const releaseNew = holdAnswers();
        chooseAddress(second);
        releaseNew();
        await pause(50);
        releaseOld();
        await pause(50);
        check(shows(second), "an outdated answer is shown: " + $("pairing-url").textContent);

        $("verbose-log").click();
        press($("save-btn"));
        await until(() => banner(transferRegion()), "saved");
        check(transfer().open && shows(second), "the save changes the window");

        $("token").value = "another-token-1234567890";
        press($("save-btn"));
        await until(() => !transfer().open, "a new token ends the transfer");
      },
    },
  ];

  for (const other of [
    { name: "help", button: "help-btn", dialog: "help-dialog" },
    { name: "exit", button: "exit-btn", dialog: "exit-dialog" },
  ]) {
    cases.push({
      name: "transfer window replaces the " + other.name + " window",
      page: "/",
      run: async function () {
        const release = holdAnswers();
        press(startBtn());
        press($(other.button));
        checkOpen($(other.dialog), "opened");
        release();
        await until(function () {
          return transfer().open;
        }, "the transfer window");
        check(!$(other.dialog).open, "two windows are open");
        checkOpen(transfer(), "opened");
        await settle();
        checkTabCircle(transfer(), transfer().querySelector("button"), $("pairing-cancel-btn"));
        press($("pairing-cancel-btn"));
        await untilTransferCloses("cancelled");
      },
    });
  }

  // ---- The buttons.

  const buttons = [
    { id: "regenerate-token-btn", page: "/", path: "/token/preview" },
    { id: "save-btn", page: "/", path: "/settings" },
    {
      id: "pairing-start-btn",
      page: "/",
      path: "/pairing/start",
      // The window is the answer.
      done: function () {
        return transfer().open;
      },
    },
    {
      id: "log-refresh-btn",
      page: "/log",
      path: "/api/log",
      // The new list is the answer; it has a live region of its own.
      done: function () {
        return !$("log-refresh-btn").classList.contains("is-busy");
      },
    },
    { id: "open-log-folder-btn", page: "/log", path: "/log/open-folder" },
  ];

  async function pressTwice(button, when) {
    const btn = $(button.id);
    requests = [];
    const release = holdAnswers();
    press(btn);
    await settle();
    check(btn.classList.contains("is-busy"), when + ": the button is not marked as busy");
    check(!btn.disabled, when + ": the button is disabled, which takes the focus away");
    checkFocus(btn, when + ", waiting");
    btn.click();
    await settle();
    checkRequests([button.path], when + ", pressed twice");
    release();
    await until(function () {
      return !btn.classList.contains("is-busy");
    }, when + ": the button is ready again");
  }

  for (const button of buttons) {
    cases.push({
      name: button.id + " succeeds",
      page: button.page,
      run: async function () {
        const btn = $(button.id);
        await pressTwice(button, "pressed");
        if (button.done) {
          await until(button.done, "the result");
          await settle();
          check(!banner(pageRegion()), "there is a message besides the result");
          if (button.id !== "pairing-start-btn") checkFocus(btn, "done");
          return;
        }
        const first = await untilBanner(pageRegion(), false, "pressed");
        checkFocus(btn, "done");

        // A second message is shown for its full time.
        passTime(6000);
        await pressTwice(button, "pressed again");
        await until(function () {
          return banner(pageRegion()) && banner(pageRegion()) !== first;
        }, "a new message");
        passTime(9000);
        check(banner(pageRegion()), "the timer of the first message removed the second one");
        passTime(1000);
        check(!banner(pageRegion()), "the message about the success stays");
        checkFocus(btn, "the message went away");
      },
    });
    for (const failure of ["error", "lost"]) {
      cases.push({
        name: button.id + " fails: " + failure,
        page: button.page,
        run: async function () {
          const btn = $(button.id);
          answerWith = failure;
          await pressTwice(button, "pressed");
          const message = await untilBanner(pageRegion(), true, "pressed");
          const want = failure === "lost" ? requestFailed() : "Error from the test";
          check(message.textContent === want, "message: " + message.textContent);
          checkFocus(btn, "failed");
          passTime(60000);
          check(message.isConnected, "the error went away by itself");

          // The button still works, and its result replaces the error.
          answerWith = "real";
          press(btn);
          await until(function () {
            return !message.isConnected && (button.done ? button.done() : banner(pageRegion()));
          }, "the error is replaced");
          await settle();
          if (button.done) check(!banner(pageRegion()), "there is a message besides the result");
          else await untilBanner(pageRegion(), false, "pressed again");
          if (button.id !== "pairing-start-btn") checkFocus(btn, "pressed again");
        },
      });
    }
  }

  cases.push(
    {
      name: "new token",
      page: "/",
      run: async function () {
        const before = $("token").value;
        press($("regenerate-token-btn"));
        await untilBanner(pageRegion(), false, "pressed");
        check($("token").value && $("token").value !== before, "the token is the same");
      },
    },
    {
      name: "wrong port",
      page: "/",
      setup: "port-busy",
      run: async function () {
        const port = $("lan-port");
        const error = $("lan-port-error");
        port.value = "9001";
        press($("save-btn"));
        await until(function () {
          return !error.hidden;
        }, "the error at the field");
        checkFocus(port, "rejected");
        check(error.textContent !== "" && port.getAttribute("aria-invalid") === "true", "the field is not marked");
        await settle();
        check(!banner(pageRegion()), "the error is announced twice");

        // The focus does not move, so the message is needed.
        $("settings-form").requestSubmit();
        await untilBanner(pageRegion(), true, "rejected again");
        checkFocus(port, "rejected again");

        port.value = "8765";
        press($("save-btn"));
        await until(function () {
          return error.hidden;
        }, "the mark is removed");
        check(!port.hasAttribute("aria-invalid"), "the field is still marked");
        await until(function () {
          return banner(pageRegion()) && banner(pageRegion()).classList.contains("status-ok");
        }, "saved");
        checkFocus($("save-btn"), "saved");
      },
    },
    {
      name: "log filter switched while refreshing",
      page: "/log",
      run: async function () {
        const release = holdAnswers();
        press($("log-refresh-btn"));
        press($("errors-only"));
        checkRequests(["/api/log"], "waiting");
        release();
        await until(function () {
          return window.location.search === "?errors=1";
        }, "the list for the new filter");
        checkRequests(["/api/log", "/api/log"], "done");
        checkFocus($("errors-only"), "done");
      },
    }
  );

  // ---- One case per page.

  const index = Number(document.currentScript.getAttribute("data-case"));

  function openCase(i) {
    window.location.replace(
      "/test/open?" + new URLSearchParams({ case: String(i), page: cases[i].page, setup: cases[i].setup || "" })
    );
  }

  if (index >= 0 && cases[index].before) cases[index].before();

  document.addEventListener("DOMContentLoaded", async function () {
    if (index < 0) {
      openCase(0);
      return;
    }
    let problem = "";
    try {
      await Promise.race([
        cases[index].run(),
        new Promise(function (_, reject) {
          realSetTimeout(reject, 15000, new Error("the case takes too long"));
        }),
      ]);
    } catch (err) {
      problem = String((err && err.message) || err);
    }
    if (problem) problems.unshift(problem);
    await realFetch("/test/result", {
      method: "POST",
      body: JSON.stringify({ name: cases[index].name, problems: problems, last: index === cases.length - 1 }),
    });
    if (index < cases.length - 1) openCase(index + 1);
  });
})();
