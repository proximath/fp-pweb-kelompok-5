// Local adapter until the shared api.js is available.
let renewal;
export async function request(path, method = "GET", body, retry = true) {
  const headers = {};
  if (method !== "GET") {
    headers["X-CSRF-Token"] =
      document.cookie
        .split("; ")
        .find((c) => c.startsWith("csrf_token="))
        ?.slice(11) || "";
    if (body !== undefined) headers["Content-Type"] = "application/json";
  }
  const response = await fetch(path, {
    method,
    headers,
    body: JSON.stringify(body),
  });
  if (response.status === 401 && retry) {
    renewal ??= request("/api/auth/refresh", "POST", undefined, false).finally(
      () => {
        renewal = undefined;
      },
    );
    try {
      await renewal;
    } catch (error) {
      location.assign(
        "/login?next=" +
          encodeURIComponent(location.pathname + location.search),
      );
      throw error;
    }
    return request(path, method, body, false);
  }
  if (response.status === 204) return;
  const data = await response.json();
  if (!response.ok) throw data;
  return data;
}

export async function action(button, run) {
  const message = document.getElementById("message");
  message.textContent = "";
  button.disabled = true;
  try {
    await run();
  } catch (error) {
    message.textContent =
      error.error || "Could not reach the library. Please try again.";
    for (const [name, text] of Object.entries(error.fields || {})) {
      const input = button.form?.elements.namedItem(name);
      if (input) {
        input.setCustomValidity(text);
        input.addEventListener("input", () => input.setCustomValidity(""), {
          once: true,
        });
      } else message.textContent += " " + text;
    }
    if (!button.form || button.form.reportValidity())
      message.scrollIntoView({ block: "nearest" });
  } finally {
    button.disabled = false;
  }
}
