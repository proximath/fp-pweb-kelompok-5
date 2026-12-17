"use strict";

(() => {
  const targets = [
    ".catalog-grid > *",
    ".book-review",
    ".libra-main article.card",
    ".libra-main .row > [class*='col-'] > .card",
    ".libra-main .list-group-item",
    ".libra-table tbody tr",
    ".admin-table tbody tr",
  ].join(", ");
  const step = 25;
  const longest = 12;

  const items = document.querySelectorAll(targets);
  const calm = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (calm || !("IntersectionObserver" in window)) {
    items.forEach((item) => item.classList.add("libra-in", "libra-done"));
    return;
  }

  function settle(event) {
    if (event.target === event.currentTarget && event.propertyName === "opacity") {
      event.currentTarget.classList.add("libra-done");
      event.currentTarget.style.removeProperty("--libra-delay");
      event.currentTarget.removeEventListener("transitionend", settle);
    }
  }

  const watcher = new IntersectionObserver((entries) => {
    let order = 0;
    entries.forEach((entry) => {
      if (!entry.isIntersecting) {
        return;
      }
      const item = entry.target;
      watcher.unobserve(item);
      item.style.setProperty("--libra-delay", Math.min(order, longest) * step + "ms");
      item.addEventListener("transitionend", settle);
      item.classList.add("libra-in");
      order += 1;
    });
  }, { rootMargin: "0px 0px -40px 0px" });

  items.forEach((item) => watcher.observe(item));
})();
