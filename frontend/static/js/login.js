"use strict";

const loginForm = document.getElementById("login-form");
const loginButton = loginForm.querySelector('button[type="submit"]');
const loginNext = Libra.nextPath();

if (loginNext !== "/") {
  document.querySelector("[data-switch-link]").href = "/register?next=" + encodeURIComponent(loginNext);
}

loginForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  Libra.clearErrors(loginForm);
  Libra.setBusy(loginButton, true);

  const result = await Libra.post("/api/auth/login", Libra.formValues(loginForm));
  if (result.ok) {
    window.location.assign(loginNext);
    return;
  }

  Libra.setBusy(loginButton, false);
  Libra.showErrors(loginForm, result);
});
