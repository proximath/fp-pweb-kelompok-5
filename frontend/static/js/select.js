"use strict";

(() => {
  const nativeValue = Object.getOwnPropertyDescriptor(HTMLSelectElement.prototype, "value");
  let count = 0;

  function enhance(select) {
    count += 1;
    const id = "libra-select-" + count;
    const wrap = document.createElement("div");
    wrap.className = "dropdown libra-select";

    const button = document.createElement("button");
    button.type = "button";
    button.id = id;
    button.className = select.className + " libra-select-toggle";
    button.dataset.bsToggle = "dropdown";
    button.setAttribute("aria-expanded", "false");

    const autoWidth = select.offsetWidth > 0 && select.parentElement && select.offsetWidth < select.parentElement.clientWidth - 2;
    if (autoWidth) {
      button.style.minWidth = select.offsetWidth + "px";
      wrap.classList.add("d-inline-block");
    }

    const label = select.labels && select.labels[0];
    let nameText = select.getAttribute("aria-label") || "";
    if (label && label.contains(select)) {
      nameText = Array.from(label.childNodes)
        .filter((node) => node.nodeType === Node.TEXT_NODE)
        .map((node) => node.textContent.trim())
        .join(" ")
        .trim();
    } else if (label) {
      label.id = label.id || id + "-label";
      button.setAttribute("aria-labelledby", label.id + " " + id);
    }
    if (nameText) {
      const name = document.createElement("span");
      name.id = id + "-name";
      name.className = "visually-hidden";
      name.textContent = nameText;
      wrap.append(name);
      button.setAttribute("aria-labelledby", name.id + " " + id);
    }
    if (label) {
      label.addEventListener("click", (event) => {
        if (!wrap.contains(event.target)) {
          event.preventDefault();
          button.focus();
        }
      });
    }

    const menu = document.createElement("ul");
    menu.className = "dropdown-menu libra-select-menu";
    const items = Array.from(select.options).map((option) => {
      const li = document.createElement("li");
      const item = document.createElement("button");
      item.type = "button";
      item.className = "dropdown-item";
      item.textContent = option.text;
      item.addEventListener("click", () => {
        const changed = select.value !== option.value;
        select.value = option.value;
        button.focus();
        if (changed) {
          select.dispatchEvent(new Event("change", { bubbles: true }));
        }
      });
      li.append(item);
      menu.append(li);
      return item;
    });

    function render() {
      const index = select.selectedIndex;
      button.textContent = index >= 0 ? select.options[index].text : "";
      items.forEach((item, i) => {
        item.classList.toggle("active", i === index);
        if (i === index) {
          item.setAttribute("aria-current", "true");
        } else {
          item.removeAttribute("aria-current");
        }
      });
      button.disabled = select.disabled;
    }

    Object.defineProperty(select, "value", {
      configurable: true,
      get() {
        return nativeValue.get.call(select);
      },
      set(value) {
        nativeValue.set.call(select, value);
        render();
      },
    });
    new MutationObserver(render).observe(select, { attributes: true, attributeFilter: ["disabled"] });

    button.addEventListener("shown.bs.dropdown", () => {
      const active = menu.querySelector(".active");
      if (active) {
        active.focus();
      }
    });

    select.classList.add("visually-hidden");
    select.tabIndex = -1;
    select.setAttribute("aria-hidden", "true");
    select.before(wrap);
    wrap.append(button, menu, select);
    render();
  }

  document.querySelectorAll("select.form-select:not([multiple])").forEach(enhance);
})();
