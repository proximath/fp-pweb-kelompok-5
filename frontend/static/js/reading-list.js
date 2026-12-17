"use strict";

(() => {
  const message = document.getElementById("list-message");

  function fail(title, result) {
    message.textContent = title + " " + result.error;
    message.hidden = false;
    message.scrollIntoView({ block: "nearest" });
  }

  document.querySelectorAll("[data-item]").forEach((card) => {
    const path = "/api/reading-list/" + encodeURIComponent(card.dataset.item);
    const select = card.querySelector("[data-status]");
    const remove = card.querySelector("[data-remove]");

    select.addEventListener("change", async () => {
      message.hidden = true;
      select.disabled = true;
      const result = await Libra.patch(path, { status: select.value });
      if (result.ok) {
        Libra.flash("Moved to " + select.options[select.selectedIndex].text, "“" + card.dataset.title + "”");
        window.location.reload();
        return;
      }
      select.disabled = false;
      select.value = select.dataset.current;
      fail("Couldn't move “" + card.dataset.title + "”.", result);
    });

    remove.addEventListener("click", async () => {
      message.hidden = true;
      Libra.setBusy(remove, true);
      const result = await Libra.del(path);
      if (result.ok) {
        Libra.flash("Removed from your reading list", "“" + card.dataset.title + "”");
        window.location.reload();
        return;
      }
      Libra.setBusy(remove, false);
      fail("Couldn't remove “" + card.dataset.title + "”.", result);
    });
  });

  const box = document.getElementById("recommendations");
  const price = new Intl.NumberFormat("id-ID");

  function suggestion(item) {
    const li = document.createElement("li");
    li.className = "d-flex align-items-center gap-3 mb-3";

    if (item.cover_url) {
      const img = document.createElement("img");
      img.className = "libra-thumb";
      img.src = item.cover_url;
      img.alt = "";
      img.width = 48;
      img.height = 64;
      img.loading = "lazy";
      li.append(img);
    } else {
      const blank = document.createElement("span");
      blank.className = "libra-thumb";
      li.append(blank);
    }

    const text = document.createElement("div");
    const title = document.createElement(item.gramedia_url ? "a" : "span");
    title.className = "fw-semibold d-block link-body-emphasis text-decoration-none";
    title.textContent = item.title;
    if (item.gramedia_url) {
      title.href = item.gramedia_url;
      title.target = "_blank";
      title.rel = "noopener noreferrer";
    }
    const meta = document.createElement("span");
    meta.className = "text-secondary small";
    meta.textContent = item.author + (item.price ? " · " + (item.currency === "IDR" ? "Rp " : item.currency + " ") + price.format(item.price) : "");
    text.append(title, meta);
    li.append(text);
    return li;
  }

  Libra.get("/api/reading-list/recommendations").then((result) => {
    if (!result.ok || !result.data.available) {
      return;
    }
    const data = result.data;
    box.querySelector("#recommendations-title").textContent =
      data.basis === "author" ? "More from " + data.author : "Best sellers at Gramedia";
    box.querySelector("[data-recommendations]").replaceChildren(...data.items.map(suggestion));
    box.hidden = false;
  });
})();
