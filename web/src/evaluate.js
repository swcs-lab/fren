// Menu Evaluate: kartu per person, line chart jarak antar vektor.
// State hidup hanya di memori modul ini (hilang saat halaman diganti htmx).

import Chart from "chart.js/auto";

let cards = []; // [{ id, name, pairs, threshold, chart }]
let initialized = false;
let addIndex = 0;

function listRoot() {
  return document.querySelector("[data-evaluate-list]");
}

function escapeHtml(value) {
  return String(value).replace(/[&<>"']/g, (c) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;",
  }[c]));
}

function summary(pairs) {
  if (!pairs.length) return { min: "-", max: "-", mean: "-" };
  const values = pairs.map((p) => p.distance);
  const min = Math.min(...values);
  const max = Math.max(...values);
  const mean = values.reduce((a, b) => a + b, 0) / values.length;
  return { min: min.toFixed(3), max: max.toFixed(3), mean: mean.toFixed(3) };
}

function cardMarkup(card) {
  const s = summary(card.pairs);
  return `
    <article class="card evaluate-card" data-card="${escapeHtml(card.id)}">
      <header class="card-head">
        <h3>${escapeHtml(card.name)}</h3>
        <button class="btn-ghost" type="button" data-remove="${escapeHtml(card.id)}">Remove</button>
      </header>
      <div class="evaluate-grid">
        <figure class="evaluate-photo">
          <img src="/media/${encodeURIComponent(card.id)}" alt="Foto ${escapeHtml(card.name)}" loading="lazy">
        </figure>
        <div class="evaluate-chart">
          <canvas data-chart="${escapeHtml(card.id)}" aria-label="Jarak antar vektor ${escapeHtml(card.name)}"></canvas>
        </div>
      </div>
      <p class="muted">${card.pairs.length} pasangan · min ${s.min} · max ${s.max} · mean ${s.mean}</p>
      ${card.pairs.length ? "" : '<p class="muted">Butuh minimal 2 vektor berbeda untuk dibandingkan.</p>'}
    </article>`;
}

function renderChart(card) {
  const canvas = document.querySelector(`[data-chart="${CSS.escape(card.id)}"]`);
  if (!canvas) return;
  const css = typeof document !== "undefined" ? getComputedStyle(document.documentElement) : null;
  const readToken = (name, fallback) => (css?.getPropertyValue(name).trim() || fallback);
  const theme = { accent: readToken("--accent", "#2f6bff"), text: readToken("--text-muted", "#93a3b8") };
  const labels = card.pairs.map((_, i) => String(i + 1));
  const data = card.pairs.map((p) => p.distance);

  if (card.chart) card.chart.destroy();
  card.chart = new Chart(canvas, {
    type: "line",
    data: {
      labels,
      datasets: [
        {
          label: "distance",
          data,
          borderColor: theme.accent,
          backgroundColor: "transparent",
          pointRadius: 3,
          tension: 0.25,
        },
        {
          label: "threshold",
          data: labels.map(() => card.threshold),
          borderColor: "#e05252",
          borderDash: [6, 4],
          pointRadius: 0,
          borderWidth: 1.5,
          backgroundColor: "transparent",
        },
      ],
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      scales: {
        y: { beginAtZero: true, ticks: { color: theme.text } },
        x: { ticks: { color: theme.text } },
      },
      plugins: { legend: { labels: { color: theme.text } } },
    },
  });
}

async function addPerson(id, name) {
  if (!id || cards.some((c) => c.id === id)) return;
  const resp = await fetch(`/api/v1/person/${encodeURIComponent(id)}/distances`, {
    credentials: "same-origin",
    headers: { Accept: "application/json" },
  });
  if (!resp.ok) return;
  const body = await resp.json();
  const card = { id, name, pairs: body.pairs || [], threshold: body.threshold ?? 0.45, chart: null };
  cards.push(card);

  const root = listRoot();
  if (!root) return;
  root.insertAdjacentHTML("beforeend", cardMarkup(card));
  renderChart(card);
}

function removeCard(id) {
  const idx = cards.findIndex((c) => c.id === id);
  if (idx === -1) return;
  if (cards[idx].chart) cards[idx].chart.destroy();
  cards.splice(idx, 1);
  document.querySelector(`[data-card="${CSS.escape(id)}"]`)?.remove();
}

export function initEvaluate() {
  const root = listRoot();
  if (!root) {
    // Halaman lain: chart lama dibersihkan agar tidak bocor.
    cards.forEach((c) => c.chart?.destroy());
    cards = [];
    return;
  }
  if (initialized) return;
  initialized = true;

  document.querySelector("[data-evaluate-add-btn]")?.addEventListener("click", () => {
    const sel = document.querySelector("[data-evaluate-select]");
    if (!sel) return;
    const opt = sel.selectedOptions[0];
    if (!opt) return;
    addIndex += 1;
    addPerson(opt.value, opt.textContent.trim());
    opt.remove();
  });

  root.addEventListener("click", (ev) => {
    const btn = ev.target.closest("[data-remove]");
    if (btn) removeCard(btn.dataset.remove);
  });

  // Halaman ini baru dibuka: mulai dari kosong.
  if (addIndex === 0) cards = [];
}
