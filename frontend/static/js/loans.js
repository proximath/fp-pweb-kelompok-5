"use strict";

(() => {
  const message = document.getElementById("loan-message");
  const flashKey = "libra-loan-message";
  const perDay = Number(message.dataset.penaltyPerDay) || 1;

  function show(kind, title, text) {
    message.className = "alert alert-" + kind;
    message.setAttribute("role", kind === "success" ? "status" : "alert");
    message.querySelector("[data-message-title]").textContent = title;
    message.querySelector("[data-message-text]").textContent = text;
    message.hidden = false;
  }

  function day(value) {
    return new Date(value).toLocaleDateString("en-GB", { day: "numeric", month: "short", year: "numeric" });
  }

  function plural(n) {
    return n === 1 ? "1 day" : n + " days";
  }

  function summary(result, button) {
    const loan = result.loan;
    const title = "Returned “" + loan.book.title + "”";
    if (result.penalty_days === 0) {
      return { title, text: "It was on time. Thank you!" };
    }
    const late = "It was " + plural(result.penalty_days / perDay) + " late, so ";
    const until = result.blocked_until ? day(result.blocked_until) : "";
    if (button.dataset.name) {
      return { title, text: late + button.dataset.name + " can't borrow until " + until + "." };
    }
    return { title, text: late + "you can borrow again after " + until + "." };
  }

  const saved = sessionStorage.getItem(flashKey);
  if (saved) {
    sessionStorage.removeItem(flashKey);
    try {
      const flash = JSON.parse(saved);
      show("success", flash.title, flash.text);
    } catch {
      sessionStorage.removeItem(flashKey);
    }
  }

  document.querySelectorAll("[data-return]").forEach((button) => {
    button.addEventListener("click", async () => {
      message.hidden = true;
      Libra.setBusy(button, true);
      const result = await Libra.post("/api/loans/" + encodeURIComponent(button.dataset.return) + "/return");
      if (result.ok) {
        sessionStorage.setItem(flashKey, JSON.stringify(summary(result.data, button)));
        window.location.reload();
        return;
      }
      Libra.setBusy(button, false);
      show("danger", "Couldn't return “" + button.dataset.title + "”", result.error);
      message.scrollIntoView({ block: "nearest" });
    });
  });
})();
