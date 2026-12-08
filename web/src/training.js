// Training review card: Assign | New tabs.
// Progressive enhancement: without JS both panels stay visible, so the form
// still works. The `hidden` attribute is only ever set from here.

function panels() {
  return Array.from(document.querySelectorAll("[data-review-panel]"));
}

function tabs() {
  return Array.from(document.querySelectorAll("[data-review-tab]"));
}

function activate(name) {
  tabs().forEach((tab) => {
    const active = tab.dataset.reviewTab === name;
    tab.classList.toggle("is-active", active);
    tab.setAttribute("aria-selected", String(active));
  });
  panels().forEach((panel) => {
    const active = panel.dataset.reviewPanel === name;
    panel.hidden = !active;
    if (active) {
      // Focus the first field so keyboard users land in the right place.
      panel.querySelector("select, input")?.focus({ preventScroll: true });
    }
  });
}

let initialized = false;

export function initReviewTabs() {
  const list = tabs();
  if (!list.length) return;

  // Re-apply state after an htmx swap even if listeners already exist.
  const current = list.find((tab) => tab.getAttribute("aria-selected") === "true");
  activate(current?.dataset.reviewTab || "assign");

  if (initialized) return;
  initialized = true;

  list.forEach((tab) => {
    tab.addEventListener("click", () => activate(tab.dataset.reviewTab));
  });
}
