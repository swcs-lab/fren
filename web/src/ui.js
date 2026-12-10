// Animasi UI (GSAP): sidebar collapse/expand dan transisi tema.
// Semua efek menghormati prefers-reduced-motion.
import gsap from "gsap";

const reduce = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

export function initSidebar() {
  const body = document.body;
  const sidebar = document.getElementById("sidebar");
  const toggle = document.getElementById("sidebar-toggle");
  if (!sidebar || !toggle) return;

  let busy = false;

  toggle.addEventListener("click", () => {
    if (busy) return;
    const collapse = !body.classList.contains("sidebar-collapsed");
    const main = document.querySelector(".main");

    if (reduce() || !collapse) {
      if (!collapse) animateExpand(body, sidebar, main, toggle);
      return;
    }
    animateCollapse(body, sidebar, main, toggle);
  });

  function animateCollapse(b, sb, main, btn) {
    busy = true;
    // Ukur sebelum class berubah supaya animasi tidak melompat.
    const widthBefore = sb.getBoundingClientRect().width;
    gsap.to(sb, {
      width: 84,
      duration: 0.32,
      ease: "power2.inOut",
      onComplete: () => {
        gsap.set(sb, { clearProps: "width" });
        b.classList.add("sidebar-collapsed");
        btn.setAttribute("aria-expanded", "false");
        localStorage.setItem("sidebar", "collapsed");
        busy = false;
      },
    });
    if (main) gsap.fromTo(main, { x: -10, opacity: 0.85 }, { x: 0, opacity: 1, duration: 0.34, ease: "power2.out" });
    gsap.to(SIDEBAR_TEXT(sb), { opacity: 0, duration: 0.12, ease: "none" });
    gsap.to(btn, { rotate: 180, duration: 0.32, ease: "power2.inOut" });
    // widthBefore dipakai hanya sebagai dokumentasi titik awal; clearProp di atas menormalkan.
    void widthBefore;
  }

  function animateExpand(b, sb, main, btn) {
    busy = true;
    b.classList.remove("sidebar-collapsed");
    btn.setAttribute("aria-expanded", "true");
    localStorage.setItem("sidebar", "open");
    const target = 236;
    gsap.fromTo(sb, { width: 84 }, {
      width: target,
      duration: 0.32,
      ease: "power2.inOut",
      onComplete: () => {
        gsap.set(sb, { clearProps: "width" });
        busy = false;
      },
    });
    gsap.fromTo(SIDEBAR_TEXT(sb), { opacity: 0 }, { opacity: 1, duration: 0.22, delay: 0.08, ease: "power1.out" });
    gsap.to(btn, { rotate: 0, duration: 0.32, ease: "power2.inOut" });
    if (main) gsap.fromTo(main, { x: 8 }, { x: 0, duration: 0.3, ease: "power2.out" });
  }
}

function SIDEBAR_TEXT(sidebar) {
  return sidebar.querySelectorAll(".brand-text, .nav-item span, .logout span");
}

// Transisi tema: fade singkat lewat overlay supaya tidak "flash bang".
export function initTheme() {
  const key = "theme";
  const root = document.documentElement;
  const toggle = document.getElementById("theme-toggle");

  function apply(dark) {
    root.classList.toggle("dark", dark);
    if (toggle) toggle.setAttribute("aria-pressed", dark ? "true" : "false");
  }

  apply(localStorage.getItem(key) === "dark");

  if (!toggle) return;
  toggle.addEventListener("click", () => {
    const dark = !root.classList.contains("dark");
    localStorage.setItem(key, dark ? "dark" : "light");

    if (reduce()) {
      apply(dark);
      window.dispatchEvent(new Event("themechange"));
      return;
    }

    // Overlay tipis menutup satu frame pergantian warna, lalu memudar.
    const veil = document.createElement("div");
    veil.className = "theme-veil";
    document.body.appendChild(veil);
    gsap.set(veil, { opacity: 0 });

    gsap.timeline()
      .to(veil, { opacity: 1, duration: 0.14, ease: "power1.out" })
      .add(() => {
        apply(dark);
        window.dispatchEvent(new Event("themechange"));
      })
      .to(veil, { opacity: 0, duration: 0.22, ease: "power1.in", onComplete: () => veil.remove() });
  });
}

// Toast reusable: muncul dari kanan, auto-dismiss 5s (error tetap sampai ditutup),
// tombol x untuk menutup. Dipakai untuk semua pesan sukses/error form.
// initFaceBoxes menempatkan kotak wajah dari data-box tanpa inline style (CSP).
export function initFaceBoxes(root = document) {
  root.querySelectorAll(".review-photo[data-frame]").forEach((fig) => {
    const [fw, fh] = (fig.dataset.frame || "").split("x").map(Number);
    if (!fw || !fh) return;
    fig.querySelectorAll(".face-box[data-box]").forEach((box) => {
      const [x, y, w, h] = (box.dataset.box || "").split(",").map(Number);
      box.style.left = `${(x / fw) * 100}%`;
      box.style.top = `${(y / fh) * 100}%`;
      box.style.width = `${(w / fw) * 100}%`;
      box.style.height = `${(h / fh) * 100}%`;
    });
  });
}

export function initToasts() {
  const stack = document.getElementById("toast-stack");
  if (!stack) return;

  const dismiss = (el) => {
    if (el.dataset.leaving === "1") return;
    el.dataset.leaving = "1";
    if (reduce()) {
      el.remove();
      return;
    }
    gsap.to(el, {
      opacity: 0,
      x: 24,
      height: 0,
      marginBottom: -8,
      duration: 0.22,
      ease: "power2.in",
      onComplete: () => el.remove(),
    });
  };

  const show = (el, autoDismiss) => {
    if (reduce()) {
      if (autoDismiss) setTimeout(() => dismiss(el), autoDismiss);
      return;
    }
    gsap.fromTo(el, { opacity: 0, x: 28 }, { opacity: 1, x: 0, duration: 0.26, ease: "power2.out" });
    if (autoDismiss) setTimeout(() => dismiss(el), autoDismiss);
  };

  stack.querySelectorAll("[data-toast]").forEach((el) => {
    // Pesan sukses hilang sendiri; error dibiarkan agar terbaca.
    const auto = el.classList.contains("toast-ok") ? 5000 : 0;
    show(el, auto);
  });

  stack.addEventListener("click", (event) => {
    const btn = event.target.closest && event.target.closest("[data-toast-close]");
    if (!btn) return;
    dismiss(btn.closest("[data-toast]"));
  });
}

// API untuk memunculkan toast dari JS (mis. setelah operasi htmx).
export function toast(message, kind = "ok") {
  const stack = document.getElementById("toast-stack");
  if (!stack || !message) return;
  const el = document.createElement("div");
  el.className = "toast toast-" + (kind === "error" ? "error" : "ok");
  el.setAttribute("role", kind === "error" ? "alert" : "status");
  el.dataset.toast = "";
  const text = document.createElement("span");
  text.className = "toast-text";
  text.textContent = message;
  const close = document.createElement("button");
  close.type = "button";
  close.className = "toast-close";
  close.setAttribute("aria-label", "Close notification");
  close.dataset.toastClose = "";
  close.textContent = "×";
  el.append(text, close);
  stack.append(el);
  if (reduce()) {
    if (kind !== "error") setTimeout(() => el.remove(), 5000);
    return;
  }
  gsap.fromTo(el, { opacity: 0, x: 28 }, { opacity: 1, x: 0, duration: 0.26, ease: "power2.out" });
  if (kind !== "error") setTimeout(() => el.remove(), 5000);
}
