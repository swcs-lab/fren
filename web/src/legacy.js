// Preferensi tema (light/dark) dipakai semua halaman.
(function () {
  var key = "theme";
  function apply(dark) {
    document.documentElement.classList.toggle("dark", dark);
    var button = document.getElementById("theme-toggle");
    if (button) button.setAttribute("aria-pressed", dark ? "true" : "false");
  }
  apply(localStorage.getItem(key) === "dark");
  var toggle = document.getElementById("theme-toggle");
  if (toggle) {
    toggle.addEventListener("click", function () {
      var dark = !document.documentElement.classList.contains("dark");
      localStorage.setItem(key, dark ? "dark" : "light");
      apply(dark);
      window.dispatchEvent(new Event("themechange"));
    });
  }
})();

// Sidebar collapse + polling training + konfirmasi form. Aman untuk CSP (tanpa eval).
(function () {
  var body = document.body;
  var toggle = document.getElementById("sidebar-toggle");
  if (toggle) {
    if (localStorage.getItem("sidebar") === "collapsed") {
      body.classList.add("sidebar-collapsed");
      toggle.setAttribute("aria-expanded", "false");
    }
    toggle.addEventListener("click", function () {
      body.classList.toggle("sidebar-collapsed");
      var collapsed = body.classList.contains("sidebar-collapsed");
      localStorage.setItem("sidebar", collapsed ? "collapsed" : "open");
      toggle.setAttribute("aria-expanded", collapsed ? "false" : "true");
    });
  }

  var target = document.querySelector("[data-training]");
  var pct = document.getElementById("pct");
  if (target && pct) {
    var id = target.dataset.training;
    var timer = setInterval(function () {
      fetch("/training/status/" + encodeURIComponent(id), { credentials: "same-origin" })
        .then(function (r) { return r.ok ? r.json() : Promise.reject(r.status); })
        .then(function (d) {
          pct.textContent = d.progress;
          if (d.status !== "training") {
            clearInterval(timer);
            window.location.reload();
          }
        })
        .catch(function () {});
    }, 1000);
  }

  function markActive() {
    var path = window.location.pathname;
    var links = Array.prototype.slice.call(document.querySelectorAll(".nav-item[href]"));
    var best = null;
    links.forEach(function (a) {
      var href = a.getAttribute("href");
      if (path === href || (href !== "/" && path.indexOf(href + "/") === 0)) {
        if (!best || href.length > best.getAttribute("href").length) best = a;
      }
    });
    links.forEach(function (a) { a.classList.remove("active"); });
    if (best) best.classList.add("active");
  }
  document.body.addEventListener("htmx:afterSwap", markActive);
  window.addEventListener("popstate", markActive);
  markActive();

  // Search datatable: debounce htmx mengganti #page, jadi fokus input hilang.
  // Simpan elemen yang sedang fokus, lalu pulihkan ke input search baru setelah swap.
  var focusSearch = false;
  document.addEventListener("focusin", function (event) {
    focusSearch = !!(event.target.closest && event.target.closest("[data-dt-search] input"));
  });
  document.body.addEventListener("htmx:afterSwap", function () {
    if (!focusSearch) return;
    var input = document.querySelector("[data-dt-search] input[name=q]");
    if (!input) return;
    var end = input.value.length;
    input.focus({ preventScroll: true });
    input.setSelectionRange(end, end);
  });

  // Tombol refresh datatable: muat ulang tabel yang sedang tampil (termasuk q/page).
  document.addEventListener("click", function (event) {
    var button = event.target.closest && event.target.closest("[data-dt-refresh]");
    if (!button) return;
    event.preventDefault();
    var url = window.location.pathname + window.location.search;
    if (window.htmx) {
      window.htmx.ajax("GET", url, { target: "#page", swap: "innerHTML" });
    } else {
      window.location.reload();
    }
  });

  document.addEventListener("change", function (event) {
    var select = event.target.closest && event.target.closest(".dt-size");
    if (!select) return;
    var option = select.options[select.selectedIndex];
    var target = option && option.getAttribute("data-url");
    if (!target) return;
    if (window.htmx) {
      window.htmx.ajax("GET", target, { target: "#page", swap: "innerHTML" });
      window.history.pushState({}, "", target);
      markActive();
    } else {
      window.location.href = target;
    }
  });

  // Dialog konfirmasi reusable: semua form destructive wajib lewat sini.
  // Form menandai dirinya dengan data-confirm-title / data-confirm-text.
  var dlg = document.getElementById("dlg-confirm");
  var pending = null;

  function openConfirm(form) {
    if (!dlg || typeof dlg.showModal !== "function") return false;
    pending = form;
    var title = dlg.querySelector("[data-dlg-title]");
    var text = dlg.querySelector("[data-dlg-text]");
    var ok = dlg.querySelector("[data-dlg-ok]");
    if (title) title.textContent = form.getAttribute("data-confirm-title") || "Konfirmasi";
    if (text) text.textContent = form.getAttribute("data-confirm-text") || "Lanjutkan?";
    if (ok) ok.textContent = form.getAttribute("data-confirm-ok") || "Hapus";
    dlg.showModal();
    return true;
  }

  if (dlg) {
    dlg.addEventListener("close", function () {
      if (dlg.returnValue !== "ok" || !pending) return;
      var form = pending;
      pending = null;
      form.dataset.confirmed = "1";
      form.requestSubmit();
    });
  }

  // Form yang dirender ulang htmx juga tertangkap karena listener di body.
  document.body.addEventListener("submit", function (event) {
    var form = event.target;
    if (!form.matches || !form.matches("form[data-confirm-title]")) return;
    if (form.dataset.confirmed === "1") {
      delete form.dataset.confirmed;
      return;
    }
    event.preventDefault();
    if (!openConfirm(form)) {
      if (window.confirm(form.getAttribute("data-confirm-text") || "Lanjutkan?")) {
        form.dataset.confirmed = "1";
        form.requestSubmit();
      }
    }
  }, true);

  // Fallback untuk dialog statis lama (data-confirm tanpa judul).
  document.body.addEventListener("submit", function (event) {
    var form = event.target;
    if (!form.matches || !form.matches("form[data-confirm]")) return;
    if (form.dataset.confirmed === "1") {
      delete form.dataset.confirmed;
      return;
    }
    event.preventDefault();
    if (window.confirm(form.getAttribute("data-confirm"))) {
      form.dataset.confirmed = "1";
      form.requestSubmit();
    }
  }, true);
})();

// WebSocket dashboard: hanya terhubung saat halaman /dashboard aktif.
(function () {
  var socket = null;
  var reconnect = null;
  var refreshTimer = null;

  function isDashboard() { return window.location.pathname === "/dashboard"; }

  function closeSocket() {
    if (reconnect) { clearTimeout(reconnect); reconnect = null; }
    if (socket) {
      socket.onclose = null;
      try { socket.close(); } catch (_) {}
      socket = null;
    }
  }

  function refreshFromSocket() {
    if (!isDashboard()) return;
    if (refreshTimer) clearTimeout(refreshTimer);
    refreshTimer = setTimeout(function () {
      if (window.htmx) window.htmx.ajax("GET", "/dashboard", { target: "#page", swap: "innerHTML" });
    }, 250);
  }

  function connectSocket() {
    if (!isDashboard()) { closeSocket(); return; }
    if (socket && (socket.readyState === 0 || socket.readyState === 1)) return;
    var proto = window.location.protocol === "https:" ? "wss://" : "ws://";
    socket = new WebSocket(proto + window.location.host + "/ws/dashboard");
    socket.onmessage = refreshFromSocket;
    socket.onclose = function () {
      socket = null;
      if (isDashboard()) reconnect = setTimeout(connectSocket, 2000);
    };
    socket.onerror = function () { try { socket.close(); } catch (_) {} };
  }

  function syncSocket() {
    if (isDashboard()) connectSocket(); else closeSocket();
  }

  document.body.addEventListener("htmx:afterSwap", syncSocket);
  document.body.addEventListener("htmx:afterSettle", syncSocket);
  window.addEventListener("popstate", function () { setTimeout(syncSocket, 60); });
  syncSocket();
})();
