// Playground Stream: kamera -> WebRTC -> server (ffmpeg + face) -> data channel.
// Overlay box/nama digambar di canvas 2D di atas elemen <video>.

const ICE_SERVERS = [{ urls: "stun:stun.l.google.com:19302" }];

function root() {
  return document.querySelector("[data-stream]");
}

function setStatus(text) {
  const el = root()?.querySelector("[data-stream-status]");
  if (el) el.textContent = text;
}

function showPanel(tab) {
  const identify = document.getElementById("panel-identify");
  const stream = document.getElementById("panel-stream");
  if (!identify || !stream) return;
  const isStream = tab === "stream";
  identify.hidden = isStream;
  stream.hidden = !isStream;
  document.querySelectorAll(".tabs .tab").forEach((btn) => {
    const active = btn.dataset.tab === tab;
    btn.classList.toggle("is-active", active);
    btn.setAttribute("aria-selected", String(active));
  });
  if (isStream) initStreamPanel();
}

let active = null; // { pc, ws, stream, canvas, ctx, raf }

function stopStream() {
  if (!active) return;
  const { pc, ws, stream, raf } = active;
  cancelAnimationFrame(raf);
  try { ws.close(); } catch (_) { /* sudah tertutup */ }
  try { pc.close(); } catch (_) { /* sudah tertutup */ }
  stream.getTracks().forEach((t) => t.stop());
  const video = root()?.querySelector("[data-stream-video]");
  if (video) {
    video.srcObject = null;
    video.hidden = true;
  }
  active = null;
  const start = root()?.querySelector("[data-stream-start]");
  const stop = root()?.querySelector("[data-stream-stop]");
  if (start) start.disabled = false;
  if (stop) stop.disabled = true;
  setStatus("");
}

function drawOverlay(canvas, video, payload) {
  const ctx = canvas.getContext("2d");
  const rect = video.getBoundingClientRect();
  const dpr = window.devicePixelRatio || 1;
  canvas.width = Math.round(rect.width * dpr);
  canvas.height = Math.round(rect.height * dpr);
  canvas.style.width = `${rect.width}px`;
  canvas.style.height = `${rect.height}px`;
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, rect.width, rect.height);
  if (!payload || !payload.faces) return;

  const sx = rect.width / payload.w;
  const sy = rect.height / payload.h;
  ctx.lineWidth = 2;
  ctx.font = "13px system-ui, sans-serif";
  ctx.textBaseline = "bottom";

  for (const face of payload.faces) {
    const { x, y, w, h } = face.box;
    const color = face.status === "MATCH" ? "#3ddc97" : "#f4c542";
    ctx.strokeStyle = color;
    ctx.strokeRect(x * sx, y * sy, w * sx, h * sy);
    const label = face.status === "MATCH"
      ? `${face.match} · ${face.distance.toFixed(3)}`
      : `UNKNOWN · ${face.distance.toFixed(3)}`;
    const tw = ctx.measureText(label).width + 8;
    const ty = Math.max(y * sy - 4, 16);
    ctx.fillStyle = color;
    ctx.fillRect(x * sx, ty - 16, tw, 16);
    ctx.fillStyle = "#0b1220";
    ctx.fillText(label, x * sx + 4, ty);
  }
}

async function startStream() {
  const panel = root();
  if (!panel || active) return;
  const start = panel.querySelector("[data-stream-start]");
  const stop = panel.querySelector("[data-stream-stop]");
  const video = panel.querySelector("[data-stream-video]");
  const canvas = panel.querySelector("[data-stream-canvas]");

  const width = Number(panel.dataset.width) || 640;
  const height = Number(panel.dataset.height) || 480;

  if (!navigator.mediaDevices?.getUserMedia) {
    setStatus("camera unavailable");
    if (start) start.disabled = true;
    return;
  }

  if (start) start.disabled = true;
  setStatus("meminta izin kamera…");

  let media;
  try {
    media = await navigator.mediaDevices.getUserMedia({
      video: { width: { ideal: width }, height: { ideal: height } },
      audio: false,
    });
  } catch (_) {
    setStatus("camera unavailable");
    if (start) start.disabled = false;
    return;
  }

  video.srcObject = media;
  video.hidden = false;
  await video.play().catch(() => {});

  const wsProto = window.location.protocol === "https:" ? "wss://" : "ws://";
  const ws = new WebSocket(`${wsProto}${window.location.host}/ws/stream`);
  const pc = new RTCPeerConnection({ iceServers: ICE_SERVERS });
  active = { pc, ws, stream: media, canvas, raf: 0 };

  let lastPayload = null;
  const dc = pc.createDataChannel("results");
  dc.onmessage = (ev) => {
    try { lastPayload = JSON.parse(ev.data); } catch (_) { lastPayload = null; }
  };

  media.getVideoTracks().forEach((track) => pc.addTrack(track, media));

  pc.onicecandidate = (ev) => {
    if (ev.candidate && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify({ type: "ice", candidate: ev.candidate.toJSON() }));
    }
  };

  const render = () => {
    if (!active) return;
    drawOverlay(canvas, video, lastPayload);
    active.raf = requestAnimationFrame(render);
  };
  active.raf = requestAnimationFrame(render);

  ws.onopen = async () => {
    const offer = await pc.createOffer();
    await pc.setLocalDescription(offer);
    ws.send(JSON.stringify({ type: "offer", sdp: pc.localDescription }));
  };

  ws.onmessage = async (ev) => {
    let msg;
    try { msg = JSON.parse(ev.data); } catch (_) { return; }
    if (msg.type === "answer" && msg.sdp) {
      await pc.setRemoteDescription(msg.sdp);
      setStatus("stream aktif");
      if (stop) stop.disabled = false;
    } else if (msg.type === "ice" && msg.candidate) {
      await pc.addIceCandidate(msg.candidate).catch(() => {});
    } else if (msg.type === "ready") {
      setStatus("stream aktif");
    } else if (msg.type === "error") {
      setStatus(msg.message || "stream error");
      stopStream();
    }
  };

  ws.onclose = () => {
    if (active) setStatus("koneksi stream berakhir");
    stopStream();
  };
  ws.onerror = () => setStatus("koneksi stream gagal");
}

let initialized = false;

export function initStreamPanel() {
  const panel = root();
  if (!panel) return;
  if (!initialized) {
    initialized = true;
    document.querySelectorAll(".tabs .tab").forEach((btn) => {
      btn.addEventListener("click", () => showPanel(btn.dataset.tab));
    });
    panel.querySelector("[data-stream-start]")?.addEventListener("click", startStream);
    panel.querySelector("[data-stream-stop]")?.addEventListener("click", stopStream);
  }
  if (!navigator.mediaDevices?.getUserMedia) {
    setStatus("camera unavailable");
    const start = panel.querySelector("[data-stream-start]");
    if (start) start.disabled = true;
  }
}
