"use strict";

(() => {
  const box = document.getElementById("loan-box");
  const select = box && box.querySelector("[data-reading]");
  if (!select) {
    return;
  }
  const note = box.querySelector("[data-reading-note]");
  const path = "/api/reading-list/" + encodeURIComponent(box.dataset.book);
  select.value = select.dataset.current;

  select.addEventListener("change", async () => {
    const before = select.dataset.current;
    const after = select.value;
    note.textContent = "";
    select.disabled = true;
    let result;
    if (after === "") {
      result = await Libra.del(path);
    } else if (before === "") {
      result = await Libra.post("/api/reading-list", { book_id: Number(box.dataset.book), status: after });
    } else {
      result = await Libra.patch(path, { status: after });
    }
    select.disabled = false;
    if (!result.ok) {
      select.value = before;
      note.className = "small mt-2 mb-0 text-danger";
      note.textContent = result.error;
      return;
    }
    select.dataset.current = after;
    if (after === "") {
      Libra.toast("Removed from your reading list");
    } else {
      Libra.toast("Saved to your reading list", "Marked as " + select.options[select.selectedIndex].text + ".");
    }
  });
})();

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
