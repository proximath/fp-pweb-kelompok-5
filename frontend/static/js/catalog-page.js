"use strict";

const searchForm = document.getElementById("catalog-search");
searchForm.querySelectorAll("select, input[type=checkbox]").forEach((field) => {
  field.addEventListener("change", () => searchForm.requestSubmit());
});

// Keep the typographic cover visible when the image host is unreachable.
document.querySelectorAll(".catalog-cover img").forEach((image) => {
  image.addEventListener("error", () => image.remove(), { once: true });
  if (image.complete && !image.naturalWidth) image.remove();
});
