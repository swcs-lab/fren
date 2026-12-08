// Playground Stream: camera -> WebRTC -> server (ffmpeg + face) -> data channel.
// Faces are drawn as boxes on a 2D canvas layered over the <video> element.

const ICE_SERVERS = [{ urls: "stun:stun.l.google.com:19302" }];

// The CLIENT creates the data channel: an SCTP application m-line can only be
// negotiated from the offer. The server picks the channel up via OnDataChannel
// and sends detection results through it.
const DATA_CHANNEL_LABEL = "results";

function root() {
  return document.querySelector("[data-stream]");
}

function setStatus(text) {
  const el = root()?.querySelector("[data-stream-status]");
  if (el) el.textContent = text;
}

// idle: only Start · starting: only Stop (cancel pending permission) · live: only Stop
function setButtons(mode) {
  const panel = root();
  if (!panel) return;
  const start = panel.querySelector("[data-stream-start]");
  const stop = panel.querySelector("[data-stream-stop]");
  if (start) {
    start.hidden = mode !== "idle";
    start.disabled = mode !== "idle";
  }
  if (stop) {
    stop.hidden = mode === "idle";
    stop.disabled = mode === "idle";
  }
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

let active = null; // { pc, ws, stream, canvas, video, raf, payload }

function stopStream(reason) {
  const panel = root();
  const video = panel?.querySelector("[data-stream-video]");
  const canvas = panel?.querySelector("[data-stream-canvas]");

  if (active) {
    const { pc, ws, stream, raf } = active;
    cancelAnimationFrame(raf);
    try { ws.close(); } catch (_) { /* already closed */ }
    try { pc.close(); } catch (_) { /* already closed */ }
    stream.getTracks().forEach((track) => track.stop());
    active = null;
  }

  if (video) {
    video.srcObject = null;
    video.hidden = true;
  }
  clearOverlay(canvas, video);
  setButtons("idle");
  setStatus(reason || "Stream stopped");
}

function clearOverlay(canvas, video) {
  if (!canvas) return;
  const ctx = canvas.getContext("2d");
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  if (video) {
    canvas.style.width = "0px";
    canvas.style.height = "0px";
  }
}

// Keep the canvas the same size as the video so the overlay is visible even
// before the first detection payload arrives.
function syncCanvasSize(canvas, video) {
  if (!canvas || !video) return;
  const rect = video.getBoundingClientRect();
  if (rect.width < 1 || rect.height < 1) return;
  const dpr = window.devicePixelRatio || 1;
  canvas.width = Math.round(rect.width * dpr);
  canvas.height = Math.round(rect.height * dpr);
  canvas.style.width = `${rect.width}px`;
  canvas.style.height = `${rect.height}px`;
}

function drawOverlay(canvas, video, payload) {
  syncCanvasSize(canvas, video);
  const ctx = canvas.getContext("2d");
  const dpr = window.devicePixelRatio || 1;
  const rect = video.getBoundingClientRect();
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  ctx.clearRect(0, 0, rect.width, rect.height);
  if (!payload || !Array.isArray(payload.faces) || payload.faces.length === 0) return;
  if (!payload.w || !payload.h) return;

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
  const video = panel.querySelector("[data-stream-video]");
  const canvas = panel.querySelector("[data-stream-canvas]");

  const width = Number(panel.dataset.width) || 640;
  const height = Number(panel.dataset.height) || 480;

  if (!navigator.mediaDevices?.getUserMedia) {
    setButtons("idle");
    setStatus("Camera unavailable");
    return;
  }

  setButtons("starting");
  setStatus("Requesting camera permission…");

  let media;
  try {
    media = await navigator.mediaDevices.getUserMedia({
      video: { width: { ideal: width }, height: { ideal: height } },
      audio: false,
    });
  } catch (_) {
    setButtons("idle");
    setStatus("Camera unavailable");
    return;
  }

  video.srcObject = media;
  video.hidden = false;
  await video.play().catch(() => {});
  syncCanvasSize(canvas, video);

  const wsProto = window.location.protocol === "https:" ? "wss://" : "ws://";
  const ws = new WebSocket(`${wsProto}${window.location.host}/ws/stream`);
  const pc = new RTCPeerConnection({ iceServers: ICE_SERVERS });
  active = { pc, ws, stream: media, canvas, video, raf: 0, payload: null };

  let lastPayload = null;

  // Client creates the channel; the server attaches to it.
  const dc = pc.createDataChannel(DATA_CHANNEL_LABEL);
  dc.onopen = () => setStatus("Stream active");
  dc.onmessage = (msg) => {
    try {
      lastPayload = JSON.parse(msg.data);
      if (active) active.payload = lastPayload;
    } catch (_) {
      lastPayload = null;
    }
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
    try {
      msg = JSON.parse(ev.data);
    } catch (_) {
      return;
    }
    if (msg.type === "answer" && msg.sdp) {
      await pc.setRemoteDescription(msg.sdp);
      setStatus("Stream active");
    } else if (msg.type === "ice" && msg.candidate) {
      await pc.addIceCandidate(msg.candidate).catch(() => {});
    } else if (msg.type === "ready") {
      setButtons("live");
      setStatus("Stream active");
    } else if (msg.type === "error") {
      setStatus(msg.message || "Stream error");
      stopStream(msg.message || "Stream error");
    }
  };

  ws.onclose = () => {
    if (active) stopStream("Stream connection lost");
  };
  ws.onerror = () => {
    if (active) stopStream("Stream connection failed");
  };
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
    panel.querySelector("[data-stream-start]")?.addEventListener("click", () => startStream());
    panel.querySelector("[data-stream-stop]")?.addEventListener("click", () => stopStream());
  }
  if (!navigator.mediaDevices?.getUserMedia) {
    setStatus("Camera unavailable");
    setButtons("idle");
    const start = panel.querySelector("[data-stream-start]");
    if (start) start.disabled = true;
    return;
  }
  if (!active) {
    setButtons("idle");
    let status = panel.querySelector("[data-stream-status]")?.textContent || "";
    if (!status) setStatus("");
  }
}
