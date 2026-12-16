"use strict";

document.addEventListener("click", async (event) => {
  const button = event.target.closest("[data-logout]");
  if (!button) {
    return;
  }
  button.disabled = true;
  await Libra.post("/api/auth/logout");
  window.location.assign("/login");
});
