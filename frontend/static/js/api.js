"use strict";

const Libra = (() => {
  const fallbackMessages = {
    0: "Can't reach Libra. Check your connection and try again.",
    400: "Check the highlighted fields.",
    401: "Please log in again.",
    403: "You don't have permission to do that.",
    404: "We couldn't find that.",
    409: "That can't be done right now.",
    413: "That's too large to send.",
    429: "Too many attempts. Wait a moment and try again.",
  };
  const defaultMessage = "Something went wrong. Please try again.";

  function csrfToken() {
    const prefix = "csrf_token=";
    const cookie = document.cookie.split("; ").find((part) => part.startsWith(prefix));
    return cookie ? decodeURIComponent(cookie.slice(prefix.length)) : "";
  }

  function send(method, url, body) {
    const headers = { Accept: "application/json" };
    if (body !== undefined) {
      headers["Content-Type"] = "application/json";
    }
    if (method !== "GET") {
      headers["X-CSRF-Token"] = csrfToken();
    }
    return fetch(url, {
      method,
      headers,
      credentials: "same-origin",
      body: body === undefined ? undefined : JSON.stringify(body),
    });
  }

  async function readJSON(response) {
    if (response.status === 204) {
      return null;
    }
    try {
      return await response.json();
    } catch {
      return null;
    }
  }

  function goToLogin() {
    const next = window.location.pathname + window.location.search;
    window.location.assign("/login?next=" + encodeURIComponent(next));
  }

  async function request(method, url, body) {
    let response;
    try {
      response = await send(method, url, body);
      if (response.status === 401 && !url.startsWith("/api/auth/")) {
        const refreshed = await send("POST", "/api/auth/refresh");
        if (refreshed.ok) {
          response = await send(method, url, body);
        }
        if (response.status === 401) {
          goToLogin();
        }
      }
    } catch {
      return { ok: false, status: 0, data: null, error: fallbackMessages[0], fields: {} };
    }

    const data = await readJSON(response);
    if (response.ok) {
      return { ok: true, status: response.status, data, error: "", fields: {} };
    }
    return {
      ok: false,
      status: response.status,
      data: null,
      error: (data && data.error) || fallbackMessages[response.status] || defaultMessage,
      fields: (data && data.fields) || {},
    };
  }

  function clearErrors(form) {
    form.querySelectorAll(".is-invalid").forEach((input) => input.classList.remove("is-invalid"));
    form.querySelectorAll("[data-error-for]").forEach((slot) => {
      slot.textContent = "";
    });
    const alert = form.querySelector("[data-form-error]");
    if (alert) {
      alert.textContent = "";
      alert.hidden = true;
    }
  }

  function showErrors(form, result) {
    clearErrors(form);
    let firstInvalid = null;
    let unplaced = false;

    for (const [field, message] of Object.entries(result.fields)) {
      const input = form.querySelector(`[name="${CSS.escape(field)}"]`);
      const slot = form.querySelector(`[data-error-for="${CSS.escape(field)}"]`);
      if (!input || !slot) {
        unplaced = true;
        continue;
      }
      input.classList.add("is-invalid");
      if (slot.id) {
        input.setAttribute("aria-describedby", slot.id);
      }
      slot.textContent = message;
      firstInvalid = firstInvalid || input;
    }

    const alert = form.querySelector("[data-form-error]");
    if (alert && (!firstInvalid || unplaced)) {
      alert.textContent = result.error;
      alert.hidden = false;
    }
    if (firstInvalid) {
      firstInvalid.focus();
    }
  }

  function formValues(form) {
    return Object.fromEntries(new FormData(form));
  }

  function nextPath() {
    const next = new URLSearchParams(window.location.search).get("next");
    if (!next || !next.startsWith("/")) {
      return "/";
    }
    try {
      const url = new URL(next, window.location.origin);
      if (url.origin !== window.location.origin || url.pathname === "/login" || url.pathname === "/register") {
        return "/";
      }
      return url.pathname + url.search + url.hash;
    } catch {
      return "/";
    }
  }

  function setBusy(button, busy) {
    if (busy) {
      button.dataset.idleLabel = button.textContent;
      const spinner = document.createElement("span");
      spinner.className = "spinner-border spinner-border-sm me-2";
      spinner.setAttribute("aria-hidden", "true");
      button.replaceChildren(spinner, button.dataset.busyLabel || button.textContent);
      button.setAttribute("aria-busy", "true");
      button.disabled = true;
      return;
    }
    button.textContent = button.dataset.idleLabel || button.textContent;
    button.removeAttribute("aria-busy");
    button.disabled = false;
  }

  const flashKey = "libra-flash";

  function toast(title, text) {
    let stack = document.getElementById("libra-toasts");
    if (!stack) {
      stack = document.createElement("div");
      stack.id = "libra-toasts";
      stack.className = "toast-container position-fixed bottom-0 end-0 p-3 libra-toasts";
      document.body.append(stack);
    }

    const box = document.createElement("div");
    box.className = "toast libra-toast";
    box.setAttribute("role", "status");
    box.setAttribute("aria-live", "polite");
    box.setAttribute("aria-atomic", "true");

    const body = document.createElement("div");
    body.className = "toast-body";
    const icon = document.createElement("span");
    icon.className = "libra-toast-icon";
    icon.setAttribute("aria-hidden", "true");
    const words = document.createElement("div");
    words.className = "libra-toast-text";
    const heading = document.createElement("strong");
    heading.textContent = title;
    words.append(heading);
    if (text) {
      words.append(text);
    }
    const close = document.createElement("button");
    close.type = "button";
    close.className = "btn-close btn-close-white";
    close.setAttribute("aria-label", "Close");
    close.dataset.bsDismiss = "toast";
    body.append(icon, words, close);
    box.append(body);
    stack.append(box);

    box.addEventListener("hidden.bs.toast", () => box.remove());
    bootstrap.Toast.getOrCreateInstance(box, { delay: 5000 }).show();
  }

  function flash(title, text) {
    sessionStorage.setItem(flashKey, JSON.stringify({ title, text }));
  }

  const saved = sessionStorage.getItem(flashKey);
  if (saved) {
    sessionStorage.removeItem(flashKey);
    try {
      const message = JSON.parse(saved);
      toast(String(message.title), message.text ? String(message.text) : "");
    } catch {
      sessionStorage.removeItem(flashKey);
    }
  }

  return {
    get: (url) => request("GET", url),
    post: (url, body) => request("POST", url, body),
    put: (url, body) => request("PUT", url, body),
    patch: (url, body) => request("PATCH", url, body),
    del: (url) => request("DELETE", url),
    showErrors,
    clearErrors,
    formValues,
    nextPath,
    setBusy,
    toast,
    flash,
  };
})();
