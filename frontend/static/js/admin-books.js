import { action, request } from "./catalog.js";
for (const button of document.querySelectorAll("[data-delete]")) {
  button.addEventListener("click", () => {
    const title = button.closest("article").querySelector("h2").textContent;
    if (confirm(`Remove “${title}” from the catalog?`))
      action(button, async () => {
        await request(`/api/books/${button.dataset.delete}`, "DELETE");
        location.reload();
      });
  });
}
