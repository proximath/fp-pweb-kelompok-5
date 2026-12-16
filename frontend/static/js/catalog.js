export async function request(path, method = "GET", body) {
  const send = method === "DELETE" ? Libra.del : Libra[method.toLowerCase()];
  const result = await send(path, body);
  if (!result.ok) throw result;
  return result.data;
}

export async function action(button, run) {
  const message = document.getElementById("message");
  message.textContent = "";
  Libra.setBusy(button, true);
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
    Libra.setBusy(button, false);
  }
}
