import { action, request } from "./catalog.js";
const form = document.getElementById("book-form");
const dialog = document.getElementById("book-dialog");
dialog.removeAttribute("open");
dialog.showModal();
dialog.addEventListener("close", () => {
  if (!location.pathname.endsWith("/new") && !location.pathname.endsWith("/edit"))
    return;
  location.assign("/admin/books");
});
const fields = form.elements;
const lookup = document.getElementById("lookup");
lookup?.addEventListener("submit", async (event) => {
  event.preventDefault();
  const status = document.getElementById("lookup-status");
  const list = document.getElementById("matches");
  const button = lookup.querySelector("button");
  button.disabled = true;
  list.replaceChildren();
  status.textContent = "Searching Gramedia…";
  try {
    const data = await request(
      "/api/books/lookup?" + new URLSearchParams(new FormData(lookup)),
    );
    if (!data.available) throw new Error();
    status.textContent = data.results.length
      ? "Choose an edition to fill in the book information."
      : "No matches. Try another title or enter the details below.";
    for (const item of data.results) {
      const option = document.createElement("button");
      option.type = "button";
      option.className = "list-group-item list-group-item-action";
      option.textContent = [item.title, item.author, item.format]
        .filter(Boolean)
        .join(" — ");
      option.onclick = () => {
        fields.title.value = item.title;
        fields.cover_url.value = item.cover_url || "";
        if (item.isbn) fields.isbn.value = item.isbn;
        status.textContent = `Check the ISBN and select the author${item.author ? `: ${item.author}` : ""}.`;
        list.replaceChildren();
        fields.isbn.focus();
      };
      list.append(option);
    }
  } catch {
    status.textContent = "Gramedia is unavailable. Enter the details below.";
  } finally {
    button.disabled = false;
  }
});
for (const button of form.querySelectorAll("[data-create]")) {
  button.onclick = () =>
    action(button, async () => {
      const kind = button.dataset.create;
      const input = document.getElementById(kind);
      const item = await request(`/api/${kind}`, "POST", { name: input.value });
      const select =
        kind === "authors" ? fields.author_ids : fields.category_ids;
      select.add(new Option(item.name, item.id, true, true));
      select.dispatchEvent(new Event("input"));
      input.value = "";
    });
}
const search = document.getElementById("author-search");
let timer;
search.oninput = () => {
  clearTimeout(timer);
  const q = search.value;
  timer = setTimeout(async () => {
    try {
      const names = await request(`/api/authors?q=${encodeURIComponent(q)}`);
      if (q !== search.value) return;
      const select = fields.author_ids;
      select.replaceChildren(...Array.from(select.selectedOptions));
      for (const n of names) {
        if (
          !Array.from(select.options).some(
            (option) => option.value === String(n.id),
          )
        )
          select.add(new Option(n.name, n.id));
      }
    } catch {
      document.getElementById("message").textContent =
        "Could not load authors. Try searching again.";
    }
  }, 300);
};
form.onsubmit = (event) => {
  event.preventDefault();
  action(
    event.submitter || form.querySelector("button:not([type])"),
    async () => {
      const data = new FormData(form);
      const book = Object.fromEntries(data);
      for (const key of ["stock_total", "published_year", "pages"])
        book[key] = book[key] ? Number(book[key]) : null;
      for (const key of ["author_ids", "category_ids"])
        book[key] = data.getAll(key).map(Number);
      const id = Number(form.dataset.id);
      const result = await request(
        id ? `/api/books/${id}` : "/api/books",
        id ? "PUT" : "POST",
        book,
      );
      location.assign(`/books/${result.id}`);
    },
  );
};
