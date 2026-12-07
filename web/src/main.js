import Chart from "chart.js/auto";
import "./app.css";
import "./login.css";
import "./legacy.js";
import { chartConfig, donutConfig, sparkConfig } from "./chart.js";

let charts = [];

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

initCharts();
document.body.addEventListener("htmx:afterSwap", initCharts);
window.addEventListener("themechange", initCharts);
