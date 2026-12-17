import { action, request } from "./catalog.js";
for (const button of document.querySelectorAll("[data-delete]")) {
  button.addEventListener("click", () => {
    const title = button.closest("tr").querySelector("td:first-child").textContent;
    if (confirm(`Remove “${title}” from the catalog?`))
      action(button, async () => {
        await request(`/api/books/${button.dataset.delete}`, "DELETE");
        location.reload();
      });
  });
}
