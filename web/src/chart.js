function token(name, fallback) {
  if (typeof document === "undefined") return fallback;
  const value = getComputedStyle(document.documentElement).getPropertyValue(name).trim();
  return value || fallback;
}

// Ubah JSON dari server menjadi konfigurasi Chart.js (mudah diuji).
export function chartConfig(input) {
  const data = input || {};
  const labels = Array.isArray(data.labels) ? data.labels : [];
  const values = Array.isArray(data.values) ? data.values : [];
  return {
    type: "bar",
    data: {
      labels,
      datasets: [
        { label: "Vectors", data: values, backgroundColor: token("--accent", "#2f6bff"), borderRadius: 8, maxBarThickness: 26 }
      ]
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      plugins: { legend: { display: false } },
      scales: {
        x: { grid: { display: false }, ticks: { color: token("--muted", "#6f8ca4") } },
        y: { beginAtZero: true, grid: { color: token("--chart-grid", "rgba(20,49,75,.08)") }, ticks: { color: token("--muted", "#6f8ca4"), precision: 0 } }
      }
    }
  };
}

// Sparkline sederhana untuk kartu statistik.
export function sparkConfig(values) {
  const data = Array.isArray(values) ? values : [];
  return {
    type: "line",
    data: {
      labels: data.map((_, i) => i + 1),
      datasets: [
        {
          data,
          borderColor: token("--accent", "#2f6bff"),
          backgroundColor: "rgba(47,107,255,.12)",
          fill: true,
          tension: 0.35,
          pointRadius: 0,
          borderWidth: 2
        }
      ]
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      animation: false,
      plugins: { legend: { display: false }, tooltip: { enabled: false } },
      scales: {
        x: { display: false },
        y: { display: false, beginAtZero: true }
      },
      elements: { line: { capBezierPoints: true } }
    }
  };
}

// Donut untuk kartu analitik (MATCH vs UNKNOWN).
export function donutConfig(match, unknown) {
  return {
    type: "doughnut",
    data: {
      labels: ["MATCH", "UNKNOWN"],
      datasets: [
        {
          data: [Number(match) || 0, Number(unknown) || 0],
          backgroundColor: [token("--accent", "#2f6bff"), token("--chart-muted", "#d7e6ff")],
          borderWidth: 0
        }
      ]
    },
    options: {
      responsive: true,
      maintainAspectRatio: false,
      cutout: "72%",
      animation: false,
      plugins: { legend: { display: false }, tooltip: { enabled: false } }
    }
  };
}
