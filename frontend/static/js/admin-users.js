"use strict";

const usersMessage = document.getElementById("users-message");

function showUsersMessage(title, text) {
  usersMessage.querySelector("[data-message-title]").textContent = title;
  usersMessage.querySelector("[data-message-text]").textContent = text;
  usersMessage.hidden = false;
  usersMessage.scrollIntoView({ block: "nearest" });
}

function patchUser(row, body) {
  usersMessage.hidden = true;
  return Libra.patch("/api/users/" + encodeURIComponent(row.dataset.user), body);
}

document.querySelectorAll("[data-role-select]").forEach((select) => {
  select.addEventListener("change", async () => {
    const row = select.closest("tr");
    select.disabled = true;
    const result = await patchUser(row, { role: select.value });
    select.disabled = false;
    if (!result.ok) {
      select.value = select.dataset.current;
      showUsersMessage("Can't change the role of " + row.dataset.name, result.error);
      return;
    }
    select.dataset.current = result.data.role;
    Libra.toast("Role changed", row.dataset.name + " is now " + (result.data.role === "admin" ? "an admin." : "a member."));
  });
});

document.querySelectorAll("[data-deactivate]").forEach((button) => {
  button.addEventListener("click", async () => {
    const row = button.closest("tr");
    if (!window.confirm("Deactivate " + row.dataset.name + "? They will be logged out and can't log in again.")) {
      return;
    }
    Libra.setBusy(button, true);
    const result = await patchUser(row, { is_active: false });
    if (result.ok) {
      Libra.flash("Deactivated " + row.dataset.name, "They were logged out everywhere.");
      window.location.reload();
      return;
    }
    Libra.setBusy(button, false);
    showUsersMessage("Can't deactivate " + row.dataset.name, result.error);
  });
});
