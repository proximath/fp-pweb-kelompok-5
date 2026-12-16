"use strict";

function profileDone(form, text) {
  form.querySelector("[data-form-done]").textContent = text;
}

const profileForm = document.getElementById("profile-form");
const profileButton = profileForm.querySelector('button[type="submit"]');

profileForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  Libra.clearErrors(profileForm);
  profileDone(profileForm, "");
  Libra.setBusy(profileButton, true);

  const result = await Libra.put("/api/me", Libra.formValues(profileForm));
  Libra.setBusy(profileButton, false);
  if (!result.ok) {
    Libra.showErrors(profileForm, result);
    return;
  }

  profileForm.elements.name.value = result.data.name;
  profileForm.elements.email.value = result.data.email;
  const account = document.querySelector(".libra-account");
  if (account) {
    account.textContent = result.data.name;
  }
  profileDone(profileForm, "Saved.");
});

const passwordForm = document.getElementById("password-form");
const passwordButton = passwordForm.querySelector('button[type="submit"]');

passwordForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  Libra.clearErrors(passwordForm);
  profileDone(passwordForm, "");

  const values = Libra.formValues(passwordForm);
  if (values.new_password !== values.confirm_password) {
    Libra.showErrors(passwordForm, {
      error: "Check the highlighted fields.",
      fields: { confirm_password: "The passwords don't match." },
    });
    return;
  }

  Libra.setBusy(passwordButton, true);
  const result = await Libra.put("/api/me/password", {
    current_password: values.current_password,
    new_password: values.new_password,
  });
  Libra.setBusy(passwordButton, false);
  if (!result.ok) {
    Libra.showErrors(passwordForm, result);
    return;
  }

  passwordForm.reset();
  profileDone(passwordForm, "Password updated. Other devices are logged out.");
});
