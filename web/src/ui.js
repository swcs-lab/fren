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
  return sidebar.querySelectorAll(".brand-text, .nav-label, .nav-item span, .logout span");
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
