"use strict";

(() => {
  const box = document.getElementById("loan-box");
  const button = box && box.querySelector("[data-borrow]");
  if (!button) {
    return;
  }
  const error = box.querySelector("[data-loan-error]");

  button.addEventListener("click", async () => {
    error.hidden = true;
    Libra.setBusy(button, true);
    const result = await Libra.post("/api/loans", { book_id: Number(box.dataset.book) });
    if (result.ok) {
      box.querySelector("[data-loan-ready]").hidden = true;
      box.querySelector("[data-loan-done]").hidden = false;
      return;
    }
    Libra.setBusy(button, false);
    error.textContent = result.error;
    error.hidden = false;
  });
})();
