package api

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/jpeg"
	"io"
	"log"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
	"github.com/pion/rtp/codecs"
	"github.com/pion/webrtc/v4"
	"github.com/pion/webrtc/v4/pkg/media/samplebuilder"

	"sawang-face-recognition/internal/store"
)

// streamIdleTimeout menutup sesi stream yang tidak mengirim apa pun lagi.
const streamIdleTimeout = 30 * time.Second

// streamDataChannel adalah nama data channel hasil deteksi. Klien yang membuat
// channel (m-line aplikasi hanya bisa dinegosiasikan dari offer); server
// menerimanya lewat OnDataChannel dan memakai label ini untuk verifikasi.
const streamDataChannel = "results"

// streamSessions memastikan satu identitas hanya punya satu sesi stream aktif.
type streamSessions struct {
	mu   sync.Mutex
	used map[string]struct{}
}

func newStreamSessions() *streamSessions { return &streamSessions{used: map[string]struct{}{}} }

func (s *streamSessions) acquire(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.used[id]; ok {
		return false
	}
	s.used[id] = struct{}{}
	return true
}

func (s *streamSessions) release(id string) {
	s.mu.Lock()
	delete(s.used, id)
	s.mu.Unlock()
}

// streamMessage adalah bentuk pesan signaling di /ws/stream.
type streamMessage struct {
	Type      string                     `json:"type"`
	SDP       *webrtc.SessionDescription `json:"sdp,omitempty"`
	Candidate *webrtc.ICECandidateInit   `json:"candidate,omitempty"`
	Message   string                     `json:"message,omitempty"`
}

type streamBox struct {
	X int `json:"x"`
	Y int `json:"y"`
	W int `json:"w"`
	H int `json:"h"`
}

type streamFace struct {
	Box      streamBox `json:"box"`
	Match    string    `json:"match"`
	Distance float64   `json:"distance"`
	Status   string    `json:"status"`
}

type streamResult struct {
	Width  int          `json:"w"`
	Height int          `json:"h"`
	Faces  []streamFace `json:"faces"`
}

var streamUpgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	CheckOrigin:     sameOrigin,
}

// streamIdentity membedakan sesi dashboard dan API key agar keduanya punya
// jatah sesi sendiri.
func (s *Server) streamIdentity(r *http.Request) string {
	if id := apiKeyID(r); id != "" {
		return "key:" + id
	}
	return "session"
}

// wsStream adalah signaling WebRTC Playground Stream.
//
// Klien → server: {"type":"offer","sdp":{...}}, {"type":"ice","candidate":{...}}
// Server → klien: {"type":"answer","sdp":{...}}, {"type":"ready"},
// {"type":"error","message":"..."}; hasil deteksi lewat data channel "results".
func (s *Server) wsStream(w http.ResponseWriter, r *http.Request) {
	identity := s.streamIdentity(r)
	if !s.streams.acquire(identity) {
		s.fail(w, r, http.StatusConflict, "stream session already active")
		return
	}
	defer s.streams.release(identity)

	conn, err := streamUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer func() { _ = conn.Close() }()

	var writeMu sync.Mutex
	send := func(m streamMessage) {
		writeMu.Lock()
		defer writeMu.Unlock()
		_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
		_ = conn.WriteJSON(m)
	}

	ffmpegPath, err := exec.LookPath("ffmpeg")
	if err != nil {
		send(streamMessage{Type: "error", Message: "ffmpeg not installed on server"})
		return
	}

	cfg := s.streamSettings()
	sessionID := uuid.Must(uuid.NewV7()).String()
	authKind := "session"
	if strings.HasPrefix(identity, "key:") {
		authKind = "key"
	}
	log.Printf("stream: session start id=%s auth=%s fps=%d res=%dx%d max_faces=%d",
		sessionID, authKind, cfg.FPS, cfg.Width, cfg.Height, cfg.MaxFaces)

	peer, err := webrtc.NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		send(streamMessage{Type: "error", Message: "failed to create peer connection"})
		return
	}
	defer func() { _ = peer.Close() }()

	peer.OnICECandidate(func(c *webrtc.ICECandidate) {
		if c == nil {
			return
		}
		init := c.ToJSON()
		send(streamMessage{Type: "ice", Candidate: &init})
	})

	// Channel dibuat oleh KLIEN: m-line aplikasi hanya bisa dinegosiasikan dari
	// offer. Kalau server yang membuatnya, SCTP tidak pernah terbentuk dan tidak
	// ada pesan yang sampai. Server menerima channel lewat OnDataChannel.
	var dc *webrtc.DataChannel
	dcReady := make(chan *webrtc.DataChannel, 1)
	peer.OnDataChannel(func(ch *webrtc.DataChannel) {
		if ch.Label() != streamDataChannel {
			return
		}
		dc = ch
		dcReady <- ch
	})

	pipe := newStreamPipeline(s, cfg, ffmpegPath, sessionID)
	defer pipe.close()
	defer func() {
		log.Printf("stream: session end id=%s duration=%s packets=%d frames=%d faces=%d logged=%t",
			sessionID, time.Since(pipe.started).Round(time.Second),
			pipe.packets, pipe.rgbFrames, pipe.faceTotal, pipe.logged)
	}()

	// Hasil deteksi dikirim lewat data channel "results" milik klien. Selama
	// channel belum terbuka, hanya hasil terbaru yang disimpan agar frame
	// pertama tidak hilang dan memori tidak tumbuh.
	var pendingMu sync.Mutex
	var pending *streamResult
	dcOpen := false

	go func() {
		for {
			select {
			case <-pipe.done:
				return
			case ch := <-dcReady:
				ch.OnOpen(func() {
					log.Printf("stream: data channel open id=%s", sessionID)
					pendingMu.Lock()
					dcOpen = true
					first := pending
					pending = nil
					pendingMu.Unlock()
					if first != nil {
						if payload, err := json.Marshal(*first); err == nil {
							_ = ch.SendText(string(payload))
						}
					}
				})
				ch.OnClose(func() {
					log.Printf("stream: data channel closed id=%s", sessionID)
					pendingMu.Lock()
					dcOpen = false
					pendingMu.Unlock()
				})
			case res := <-pipe.results:
				pendingMu.Lock()
				if !dcOpen || dc == nil {
					r := res
					pending = &r
					pendingMu.Unlock()
					continue
				}
				ch := dc
				pendingMu.Unlock()
				payload, err := json.Marshal(res)
				if err != nil {
					continue
				}
				if err := ch.SendText(string(payload)); err != nil {
					return
				}
			}
		}
	}()

	var started sync.Once
	peer.OnTrack(func(remote *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		var sb *samplebuilder.SampleBuilder
		switch remote.Codec().MimeType {
		case webrtc.MimeTypeVP8:
			sb = samplebuilder.New(64, &codecs.VP8Packet{}, 90000)
		case webrtc.MimeTypeH264:
			sb = samplebuilder.New(64, &codecs.H264Packet{}, 90000)
		default:
			send(streamMessage{Type: "error", Message: "unsupported codec: " + remote.Codec().MimeType})
			return
		}
		started.Do(func() {
			send(streamMessage{Type: "ready"})
			go pipe.run(remote.Codec().MimeType)
		})
		for {
			pkt, _, err := remote.ReadRTP()
			if err != nil {
				return
			}
			pipe.packets++
			sb.Push(pkt)
			for {
				sample := sb.Pop()
				if sample == nil {
					break
				}
				// Jangan dibuang: frame VP8/H264 saling bergantung. Blokir sebentar
				// (dengan jalan keluar) supaya rantai tetap utuh.
				select {
				case pipe.frames <- sample.Data:
				case <-pipe.done:
					return
				}
			}
		}
	})

	for {
		var msg streamMessage
		_ = conn.SetReadDeadline(time.Now().Add(streamIdleTimeout))
		if err := conn.ReadJSON(&msg); err != nil {
			return
		}
		switch msg.Type {
		case "offer":
			if msg.SDP == nil {
				send(streamMessage{Type: "error", Message: "missing sdp"})
				continue
			}
			if err := peer.SetRemoteDescription(*msg.SDP); err != nil {
				send(streamMessage{Type: "error", Message: "invalid offer"})
				continue
			}
			answer, err := peer.CreateAnswer(nil)
			if err != nil {
				send(streamMessage{Type: "error", Message: "failed to create answer"})
				continue
			}
			gather := webrtc.GatheringCompletePromise(peer)
			if err := peer.SetLocalDescription(answer); err != nil {
				send(streamMessage{Type: "error", Message: "failed to set local description"})
				continue
			}
			<-gather
			if local := peer.LocalDescription(); local != nil {
				send(streamMessage{Type: "answer", SDP: local})
			}
		case "ice":
			if msg.Candidate == nil {
				continue
			}
			if err := peer.AddICECandidate(*msg.Candidate); err != nil {
				log.Printf("stream: ice candidate: %v", err)
			}
		}
	}
}

// streamPipeline menjalankan satu proses ffmpeg per sesi: frame terkompresi
// masuk lewat stdin, frame rgb24 keluar lewat stdout, lalu dideteksi.
type streamPipeline struct {
	srv      *Server
	cfg      StreamConfig
	ffmpeg   string
	request  string
	frames   chan []byte
	results  chan streamResult
	done     chan struct{}
	closeOne sync.Once

	mu        sync.Mutex
	logged    bool
	cmd       *exec.Cmd
	started   time.Time
	packets   int
	rgbFrames int
	faceTotal int
	lastLog   time.Time
}

func newStreamPipeline(s *Server, cfg StreamConfig, ffmpegPath, requestID string) *streamPipeline {
	return &streamPipeline{
		srv: s, cfg: cfg, ffmpeg: ffmpegPath, request: requestID,
		frames:  make(chan []byte, 32),
		results: make(chan streamResult, 2),
		done:    make(chan struct{}),
		started: time.Now(),
	}
}

func (p *streamPipeline) close() {
	p.closeOne.Do(func() {
		close(p.done)
		p.mu.Lock()
		if p.cmd != nil && p.cmd.Process != nil {
			_ = p.cmd.Process.Kill()
		}
		p.mu.Unlock()
	})
}

// run memulai ffmpeg untuk codec yang dipilih browser, mengirim frame, dan
// memproses hasil deteksi. `scale` memaksa ukuran keluaran sama dengan
// konfigurasi supaya pembacaan rawvideo punya frame size yang pasti.
func (p *streamPipeline) run(mimeType string) {
	// Tanpa -fflags nobuffer: flag itu membuang paket sebelum frame lengkap
	// dan membuat VP8 gagal didekode ("Invalid data found...").
	args := []string{"-hide_banner", "-loglevel", "error"}
	switch mimeType {
	case webrtc.MimeTypeH264:
		args = append(args, "-f", "h264")
	default:
		args = append(args, "-f", "ivf")
	}
	size := strconv.Itoa(p.cfg.Width) + ":" + strconv.Itoa(p.cfg.Height)
	args = append(args,
		"-i", "pipe:0",
		"-vf", "scale="+size,
		"-f", "rawvideo", "-pix_fmt", "rgb24", "-an", "pipe:1",
	)

	cmd := exec.Command(p.ffmpeg, args...) //nolint:gosec // path dari exec.LookPath
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return
	}
	if err := cmd.Start(); err != nil {
		log.Printf("stream: ffmpeg start: %v", err)
		return
	}
	p.mu.Lock()
	p.cmd = cmd
	p.mu.Unlock()

	log.Printf("stream: ffmpeg ready codec=%s id=%s", mimeType, p.request)
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			log.Printf("stream: ffmpeg: %s", sc.Text())
		}
	}()

	// Penulis frame: VP8 harus dibungkus IVF, H264 dikirim apa adanya.
	writer := bufio.NewWriterSize(stdin, 64*1024)
	var ivf *ivfWriter
	if mimeType != webrtc.MimeTypeH264 {
		ivf = newIVFWriter(writer, p.cfg.Width, p.cfg.Height, p.cfg.FPS)
	}
	go p.pumpFrames(writer, ivf)

	p.consume(stdout)
	_ = cmd.Wait()
}

// pumpFrames menyalin frame terkompresi ke ffmpeg sesuai codec.
func (p *streamPipeline) pumpFrames(w *bufio.Writer, ivf *ivfWriter) {
	// Semua frame diteruskan: VP8/H264 antar-frame saling bergantung, membuang
	// sebagian membuat bitstream rusak ("Invalid data found when processing
	// input"). Sampling fps dilakukan saat konsumsi frame hasil decode.
	for {
		select {
		case <-p.done:
			return
		case frame, ok := <-p.frames:
			if !ok {
				return
			}
			var err error
			if ivf != nil {
				err = ivf.writeFrame(frame)
			} else {
				_, err = w.Write(frame)
			}
			if err != nil {
				return
			}
			if err := w.Flush(); err != nil {
				return
			}
		}
	}
}

// consume membaca frame rgb24 dari ffmpeg lalu mendeteksi wajah.
func (p *streamPipeline) consume(stdout io.Reader) {
	frameBytes := p.cfg.Width * p.cfg.Height * 3
	reader := bufio.NewReaderSize(stdout, frameBytes)
	buf := make([]byte, frameBytes)
	interval := time.Second / time.Duration(max(p.cfg.FPS, 1))
	nextSample := time.Now()

	for {
		select {
		case <-p.done:
			return
		default:
		}
		// Selalu baca frame dari ffmpeg (supaya pipe tidak tersumbat), tapi
		// hanya deteksi pada interval stream_fps.
		if _, err := io.ReadFull(reader, buf); err != nil {
			return
		}
		if now := time.Now(); now.Before(nextSample) {
			continue
		} else {
			nextSample = now.Add(interval)
		}
		jpg, err := rawToJPEG(buf, p.cfg.Width, p.cfg.Height)
		if err != nil {
			continue
		}
		p.rgbFrames++
		dets, err := p.srv.face.DetectAll(jpg)
		if err != nil {
			log.Printf("stream: detect error: %v", err)
			continue
		}
		if len(dets) == 0 {
			// Ringkasan saja supaya kamera sepi tidak membanjiri log.
			if time.Since(p.lastLog) > 5*time.Second {
				p.lastLog = time.Now()
				log.Printf("stream: no face yet frames=%d packets=%d", p.rgbFrames, p.packets)
			}
			continue
		}
		if len(dets) > p.cfg.MaxFaces {
			dets = dets[:p.cfg.MaxFaces]
		}
		results := make([]identifyDTO, 0, len(dets))
		faces := make([]streamFace, 0, len(dets))
		for _, d := range dets {
			res := p.srv.matchFace(d.Descriptor[:], "stream", p.request)
			results = append(results, res)
			faces = append(faces, streamFace{
				Box:      streamBox{X: d.Box.X, Y: d.Box.Y, W: d.Box.W, H: d.Box.H},
				Match:    res.Match,
				Distance: res.Distance,
				Status:   res.Status,
			})
		}
		sent := "yes"
		select {
		case p.results <- streamResult{Width: p.cfg.Width, Height: p.cfg.Height, Faces: faces}:
		default:
			sent = "no (busy)"
		}
		p.faceTotal += len(faces)
		p.lastLog = time.Now()
		first := faces[0]
		log.Printf("stream: frame #%d faces=%d sent=%s -> %s d=%.3f",
			p.rgbFrames, len(faces), sent, first.Status, first.Distance)

		// Review memakai jalur yang sama → throttle per person berlaku.
		jpgs := make([][]byte, len(dets))
		for i := range jpgs {
			jpgs[i] = jpg
		}
		reviews := p.srv.captureReviews(dets, results, jpgs)
		if reviews[0] != "" {
			name := results[0].Match
			if name == "" {
				name = "UNKNOWN"
			}
			log.Printf("stream: review created person=%s distance=%.3f", name, results[0].Distance)
		}
		p.logOnce(results[0], reviews[0])
	}
}

// logOnce menulis satu baris identify_logs per sesi (status wajah pertama).
func (p *streamPipeline) logOnce(res identifyDTO, reviewID string) {
	p.mu.Lock()
	if p.logged {
		p.mu.Unlock()
		return
	}
	p.logged = true
	p.mu.Unlock()

	_ = p.srv.st.InsertIdentifyLogEntry(store.IdentifyLog{
		PersonID: res.CandidateID, ReviewID: reviewID,
		Distance: res.Distance, Status: res.Status,
		Source: "stream", RequestID: p.request,
	})
	p.srv.notifyDashboard()
}

// rawToJPEG mengubah frame RGB24 menjadi JPEG.
func rawToJPEG(raw []byte, width, height int) ([]byte, error) {
	if len(raw) < width*height*3 {
		return nil, errors.New("short frame")
	}
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		src := y * width * 3
		dst := y * img.Stride
		for range width {
			img.Pix[dst+0] = raw[src+0]
			img.Pix[dst+1] = raw[src+1]
			img.Pix[dst+2] = raw[src+2]
			img.Pix[dst+3] = 0xff
			src += 3
			dst += 4
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
