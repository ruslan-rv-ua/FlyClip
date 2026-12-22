// A button that asks the server for something and stays on the page.

import { announceStatus, msg } from "./messages.js";

// Asks the server: a POST with the fields of an action, or a GET without fields. The answer always has
// ok, and a message if it failed; noAnswer means that FlyClip could not be reached.
export async function askServer(path, fields) {
  let reached = false;
  try {
    const request = { headers: { Accept: "application/json" } };
    if (fields) {
      request.method = "POST";
      request.body = new URLSearchParams(fields);
    }
    const resp = await fetch(path, request);
    reached = true;
    return await resp.json();
  } catch (_) {
    return { ok: false, is_error: true, noAnswer: !reached, message: msg.requestFailed || "Error" };
  }
}

export function announceAnswer(answer) {
  announceStatus(answer.message || "", !answer.ok || Boolean(answer.is_error));
}

// All steps of a pressed button: it is busy until the answer comes, another press in the meantime does
// nothing, and at the end the message of the answer is announced. showResult(answer) comes before the
// message and returns true if that has shown enough and no message is needed.
//
// A busy button is only marked, not disabled: the browser takes the focus away from a disabled button,
// and screen reader users would lose their place on the page.
export async function runAction(btn, path, fields, showResult) {
  if (btn.classList.contains("is-busy")) return;
  btn.classList.add("is-busy");
  const answer = await askServer(path, fields);
  btn.classList.remove("is-busy");
  if (showResult && showResult(answer)) return;
  announceAnswer(answer);
}
