// Komponen upload foto: tab File / Kamera. Init idempoten, aman untuk htmx swap.
// Tidak ada eval / inline handler supaya lolos CSP ketat.
import gsap from "gsap";

const CAMERA_W = 1280;
const CAMERA_H = 720;
const HINTS = {
  insecure: "Camera requires https or localhost.",
  denied: "Camera permission denied. Change it in the browser and try again.",
  nodevice: "No camera detected.",
  error: "Camera failed to open. Try again.",
  ok: "",
};

// Pesan hint Indonesian untuk tiap keadaan kamera.
export function cameraHintFor(state) {
  return HINTS[state] ?? "";
}

// Tambahkan file ke input.files. Multiple = append, single = replace.
export function addFilesToInput(input, files) {
  const dt = new DataTransfer();
  if (input.multiple) {
    for (const file of input.files || []) dt.items.add(file);
  }
  for (const file of files) dt.items.add(file);
  input.files = dt.files;
  return Array.from(input.files);
}

const reduceMotion = () => window.matchMedia("(prefers-reduced-motion: reduce)").matches;

// Ganti panel dengan fade singkat; reduced-motion hanya toggle hidden.
function swapPanel(show, hide) {
  hide.hidden = true;
  show.hidden = false;
  if (reduceMotion() || !gsap) return;
  gsap.fromTo(show, { opacity: 0 }, { opacity: 1, duration: 0.18, ease: "power1.out" });
}

function streamStop(root) {
  const video = root.querySelector("[data-camera-preview]");
  const stream = root.__photoStream;
  if (stream) stream.getTracks().forEach((track) => track.stop());
  root.__photoStream = null;
  if (video) {
    video.pause();
    video.srcObject = null;
  }
}

function thumbLines(root) {
  const input = root.querySelector('input[type="file"]');
  return Array.from((input && input.files) || []);
}

function renderThumbs(root) {
  const files = thumbLines(root);
  root.querySelectorAll("[data-thumbs]").forEach((box) => {
    box.textContent = "";
    files.forEach((file, index) => {
      const item = document.createElement("figure");
      item.className = "photo-thumb";

      const img = document.createElement("img");
      img.alt = file.name;
      img.src = URL.createObjectURL(file);
      img.addEventListener("load", () => URL.revokeObjectURL(img.src), { once: true });
      item.append(img);

      const caption = document.createElement("figcaption");
      caption.textContent = file.name;
      item.append(caption);

      const remove = document.createElement("button");
      remove.type = "button";
      remove.className = "photo-thumb-remove";
      remove.dataset.thumbRemove = String(index);
      remove.setAttribute("aria-label", "Remove " + file.name);
      remove.textContent = "\u00d7";
      item.append(remove);

      box.append(item);
    });
  });
}

// Ambil frame video, center-crop ke 1280x720.
function grabFrame(video, canvas) {
  const vw = video.videoWidth;
  const vh = video.videoHeight;
  if (!vw || !vh) return null;
  canvas.width = CAMERA_W;
  canvas.height = CAMERA_H;
  const scale = Math.max(CAMERA_W / vw, CAMERA_H / vh);
  const sw = CAMERA_W / scale;
  const sh = CAMERA_H / scale;
  const ctx = canvas.getContext("2d");
  ctx.drawImage(video, (vw - sw) / 2, (vh - sh) / 2, sw, sh, 0, 0, CAMERA_W, CAMERA_H);
  return new Promise((resolve) => canvas.toBlob(resolve, "image/jpeg", 0.92));
}

function setHint(root, state) {
  const hint = root.querySelector("[data-camera-hint]");
  if (hint) hint.textContent = cameraHintFor(state);
}

function showCaptured(root, captured) {
  const video = root.querySelector("[data-camera-preview]");
  const canvas = root.querySelector("[data-camera-canvas]");
  const shot = root.querySelector("[data-camera-shot]");
  const retake = root.querySelector("[data-camera-retake]");
  if (captured) {
    video.pause();
    video.hidden = true;
    canvas.hidden = false;
  } else {
    canvas.hidden = true;
    video.hidden = false;
    video.play().catch(() => {});
  }
  shot.hidden = captured;
  retake.hidden = !captured;
}

async function openCamera(root) {
  const video = root.querySelector("[data-camera-preview]");
  const shot = root.querySelector("[data-camera-shot]");
  if (root.__photoStream) return;

  if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia || !window.isSecureContext) {
    setHint(root, "insecure");
    if (shot) shot.disabled = true;
    return;
  }

  try {
    const stream = await navigator.mediaDevices.getUserMedia({
      video: { width: { ideal: 1280 }, height: { ideal: 720 }, facingMode: "user" },
      audio: false,
    });
    root.__photoStream = stream;
    video.srcObject = stream;
    video.play().catch(() => {});
    setHint(root, "ok");
    if (shot) shot.disabled = false;
  } catch (err) {
    const name = (err && err.name) || "";
    if (name === "NotAllowedError" || name === "SecurityError") setHint(root, "denied");
    else if (name === "NotFoundError" || name === "DevicesNotFoundError" || name === "OverconstrainedError") setHint(root, "nodevice");
    else setHint(root, "error");
  }
}

function bind(root) {
  const input = root.querySelector('input[type="file"]');
  const tabs = Array.from(root.querySelectorAll("[data-tab]"));
  const panels = {
    file: root.querySelector('[data-panel="file"]'),
    camera: root.querySelector('[data-panel="camera"]'),
  };
  const shot = root.querySelector("[data-camera-shot]");
  const retake = root.querySelector("[data-camera-retake]");

  tabs.forEach((tab) => {
    tab.addEventListener("click", () => {
      const target = tab.dataset.tab;
      if (tab.getAttribute("aria-selected") === "true") return;
      tabs.forEach((other) => other.setAttribute("aria-selected", other === tab ? "true" : "false"));
      swapPanel(panels[target], panels[target === "file" ? "camera" : "file"]);
      if (target === "camera") openCamera(root);
      else {
        streamStop(root);
        showCaptured(root, false);
      }
    });
  });

  if (input) {
    input.addEventListener("change", () => renderThumbs(root));
    renderThumbs(root);
  }

  root.addEventListener("click", async (event) => {
    const remove = event.target.closest("[data-thumb-remove]");
    if (remove && input) {
      const index = Number(remove.dataset.thumbRemove);
      const kept = Array.from(input.files || []).filter((_, i) => i !== index);
      const dt = new DataTransfer();
      kept.forEach((file) => dt.items.add(file));
      input.files = dt.files;
      renderThumbs(root);
      return;
    }

    const trigger = event.target.closest("[data-camera-shot], [data-camera-retake]");
    if (!trigger) return;

    if (trigger.hasAttribute("data-camera-retake")) {
      showCaptured(root, false);
      return;
    }

    const video = root.querySelector("[data-camera-preview]");
    const canvas = root.querySelector("[data-camera-canvas]");
    const blob = await grabFrame(video, canvas);
    if (!blob || !input) return;
    const file = new File([blob], "camera-" + Date.now() + ".jpg", { type: "image/jpeg" });
    addFilesToInput(input, [file]);
    renderThumbs(root);
    showCaptured(root, true);
    input.dispatchEvent(new Event("change", { bubbles: true }));
    setHint(root, "ok");
  });

  window.addEventListener("pagehide", () => streamStop(root));
}

export function initPhotoInputs(scope) {
  const host = scope || document;
  host.querySelectorAll("[data-photo-input]").forEach((root) => {
    if (root.dataset.photoReady === "1") return;
    root.dataset.photoReady = "1";
    bind(root);
  });
}
