"use strict";

const registerForm = document.getElementById("register-form");
const registerButton = registerForm.querySelector('button[type="submit"]');
const registerNext = Libra.nextPath();

if (registerNext !== "/") {
  document.querySelector("[data-switch-link]").href = "/login?next=" + encodeURIComponent(registerNext);
}

registerForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  Libra.clearErrors(registerForm);
  Libra.setBusy(registerButton, true);

  const result = await Libra.post("/api/auth/register", Libra.formValues(registerForm));
  if (result.ok) {
    window.location.assign(registerNext);
    return;
  }

  Libra.setBusy(registerButton, false);
  Libra.showErrors(registerForm, result);
});
