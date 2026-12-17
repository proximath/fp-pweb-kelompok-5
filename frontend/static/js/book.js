import { action, request } from "./catalog.js";
const id = document.getElementById("book").dataset.id;
const path = `/api/books/${id}`;
const cover = document.querySelector(".book-art img");
if (cover) {
  cover.addEventListener("error", () => cover.remove(), { once: true });
  if (cover.complete && !cover.naturalWidth) cover.remove();
}
request(`${path}/store-listing`)
  .then((item) => {
    if (!item.available) return;
    const link = document.getElementById("listing");
    link.href = item.gramedia_url;
    const price = new Intl.NumberFormat("id-ID", {
      style: "currency",
      currency: item.currency,
      maximumFractionDigits: 0,
    }).format(item.price);
    link.textContent = `Also at Gramedia: ${price} (${item.in_stock ? "in stock" : "out of stock"})`;
    link.hidden = false;
  })
  .catch(() => {}); // Store availability is optional.

for (const form of document.querySelectorAll("#review-form,form[data-edit]")) {
  form.addEventListener("submit", (event) => {
    event.preventDefault();
    action(event.submitter || form.querySelector("button"), async () => {
      const edit = form.dataset.edit;
      await request(
        edit ? `/api/reviews/${edit}` : `${path}/reviews`,
        edit ? "PUT" : "POST",
        {
          rating: Number(form.elements.rating.value),
          body: form.elements.body.value,
        },
      );
      if (edit) location.reload();
      else location.assign(`/books/${id}?page=1#reviews`);
    });
  });
}
for (const button of document.querySelectorAll("[data-delete]")) {
  button.addEventListener("click", () => {
    if (confirm("Delete this review?"))
      action(button, async () => {
        await request(`/api/reviews/${button.dataset.delete}`, "DELETE");
        location.reload();
      });
  });
}
