import "htmx.org";
import Chart from "chart.js/auto";
import gsap from "gsap";
import "./app.css";
import "./login.css";
import "./legacy.js";
import { chartConfig, donutConfig, sparkConfig } from "./chart.js";
import { initFaceBoxes, initSidebar, initTheme, initToasts, toast } from "./ui.js";
import { initPhotoInputs } from "./photo-input.js";
import { initStreamPanel } from "./stream.js";
import { initEvaluate } from "./evaluate.js";
import { initReviewTabs } from "./training.js";

let charts = [];

const reduceMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

function initCharts() {
  charts.forEach((chart) => {
    try { chart.destroy(); } catch (_) { /* canvas sudah hilang */ }
  });
  charts = [];

  const canvas = document.getElementById("vectors-chart");
  if (canvas) {
    charts.push(new Chart(canvas, chartConfig(JSON.parse(canvas.dataset.series || "{}"))));
    canvas.dataset.chartReady = "1";
  }

  const matchCanvas = document.getElementById("match-chart");
  if (matchCanvas) {
    charts.push(new Chart(matchCanvas, donutConfig(matchCanvas.dataset.match, matchCanvas.dataset.unknown)));
    matchCanvas.dataset.chartReady = "1";
  }

  document.querySelectorAll("canvas.spark").forEach((node) => {
    let series = JSON.parse(node.dataset.series || "[]");
    if (node.dataset.key) series = JSON.parse(node.dataset.series || "{}")[node.dataset.key] || [];
    charts.push(new Chart(node, sparkConfig(series)));
  });
}

// Animasi masuk konten halaman (htmx setelah swap).
function animatePage() {
  if (reduceMotion()) return;
  const page = document.getElementById("page");
  if (page) gsap.fromTo(page, { opacity: 0, y: 8 }, { opacity: 1, y: 0, duration: 0.28, ease: "power2.out" });
}

// Dipakai legacy.js setelah refresh tabel lewat JSON.
window.__dtAnimateRows = function (dt) {
  if (reduceMotion() || !dt) return;
  const rows = dt.querySelectorAll(".dt-table tbody tr");
  if (!rows.length) return;
  gsap.fromTo(rows, { opacity: 0, y: 6 }, { opacity: 1, y: 0, duration: 0.22, stagger: 0.02, ease: "power2.out" });
};

initTheme();
initSidebar();
initToasts();
initFaceBoxes();
initPhotoInputs();
initStreamPanel();
initEvaluate();
initReviewTabs();
window.__toast = toast;
initCharts();
animatePage();

document.body.addEventListener("htmx:afterSwap", () => {
  initCharts();
  initFaceBoxes();
  initPhotoInputs();
  initStreamPanel();
  initEvaluate();
  initReviewTabs();
  animatePage();
});
window.addEventListener("themechange", initCharts);
