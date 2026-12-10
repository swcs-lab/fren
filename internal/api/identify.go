package api

import (
	"errors"
	"math"
	"net/http"
	"time"

	"sawang-face-recognition/internal/api/dto"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
)

func faceDistance(a, b [128]float32) float64 {
	var sum float64
	for i := range a {
		d := float64(a[i] - b[i])
		sum += d * d
	}
	return math.Sqrt(sum)
}

// verify godoc
// @Summary Verify two faces 1:1
// @Description Compare two images, each with exactly one face, against verify_threshold.
// @Tags identify
// @Accept multipart/form-data
// @Produce json
// @Param image1 formData file true "first image (exactly one face)"
// @Param image2 formData file true "second image (exactly one face)"
// @Success 200 {object} dto.Verify
// @Failure 400 {object} dto.Error
// @Failure 401 {object} dto.Error
// @Failure 422 {object} dto.Error
// @Failure 429 {object} dto.Error
// @Security ApiKeyAuth
// @Router /verify [post]
func (s *Server) verify(w http.ResponseWriter, r *http.Request) {
	if !s.limiter.allow("id:"+s.clientIP(r), s.intSetting("identify_rate_limit_per_min", 30)) {
		w.Header().Set("Retry-After", "60")
		s.fail(w, r, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	if !s.acquire(r.Context()) {
		return
	}
	defer s.release()
	img1, err := readUploadImage(w, r, "image1")
	if err != nil {
		s.fail(w, r, verifyErrorStatus(err), err.Error())
		return
	}
	img2, err := readUploadImage(w, r, "image2")
	if err != nil {
		s.fail(w, r, verifyErrorStatus(err), err.Error())
		return
	}
	desc1, err := s.verifyDescriptor(img1)
	if err != nil {
		s.fail(w, r, verifyErrorStatus(err), err.Error())
		return
	}
	desc2, err := s.verifyDescriptor(img2)
	if err != nil {
		s.fail(w, r, verifyErrorStatus(err), err.Error())
		return
	}
	distance := faceDistance(desc1, desc2)
	threshold := s.thresholdVerify()
	writeJSON(w, http.StatusOK, dto.Verify{Match: distance <= threshold, Distance: distance, Threshold: threshold})
}

func (s *Server) verifyDescriptor(raw []byte) ([128]float32, error) {
	var out [128]float32
	jpg, _, _, err := face.DecodeBytes(raw)
	if err != nil {
		return out, errors.New("file is not an image")
	}
	det, err := s.face.DetectSingle(jpg)
	if err != nil {
		return out, errors.New("exactly one face is required")
	}
	return det.Descriptor, nil
}

type identifyDTO = dto.Identify

// identify godoc
// @Summary Identify a single face
// @Description Exactly one face is required; 0 or >1 returns 422.
// @Tags identify
// @Accept multipart/form-data
// @Produce json
// @Param image formData file true "gambar"
// @Success 200 {object} dto.Identify
// @Failure 422 {object} dto.Error
// @Failure 429 {object} dto.Error
// @Security ApiKeyAuth
// @Router /identify [post]
func (s *Server) identify(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() { s.metrics.observe(time.Since(start)) }()
	if !s.limiter.allow("id:"+s.clientIP(r), s.intSetting("identify_rate_limit_per_min", 30)) {
		s.metrics.inc("identify_rate_limited_total")
		w.Header().Set("Retry-After", "60")
		s.fail(w, r, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	if !s.acquire(r.Context()) {
		return
	}
	defer s.release()
	data, err := readUploadImage(w, r, "image")
	if errors.Is(err, errImageTooLarge) {
		s.fail(w, r, http.StatusBadRequest, "image is too large")
		return
	}
	if err != nil {
		s.fail(w, r, http.StatusBadRequest, "image is required")
		return
	}
	jpg, _, _, err := face.DecodeBytes(data)
	if err != nil {
		s.fail(w, r, http.StatusUnprocessableEntity, "file is not an image")
		return
	}
	det, err := s.face.DetectSingle(jpg)
	if err != nil {
		s.fail(w, r, http.StatusUnprocessableEntity, "exactly one face is required")
		return
	}
	s.metrics.inc("identify_total")
	res := s.matchFace(det.Descriptor[:], "api", reqID(r))
	reviews := s.captureReviews([]face.Detection{det}, []identifyDTO{res}, s.normalizedJPEGs(data, []face.Detection{det}))
	s.auditIdentify(r, "api", reviews[0], res, res)
	s.notifyDashboard()
	writeJSON(w, http.StatusOK, res)
}

// identifyFaces godoc
// @Summary Identify all faces
// @Description All faces (max 20) with pixel boxes in the original image.
// @Tags identify
// @Accept multipart/form-data
// @Produce json
// @Param image formData file true "gambar"
// @Success 200 {object} dto.FacesResponse
// @Failure 422 {object} dto.Error
// @Security ApiKeyAuth
// @Router /identify/faces [post]
func (s *Server) identifyFaces(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	defer func() { s.metrics.observe(time.Since(start)) }()
	if !s.limiter.allow("id:"+s.clientIP(r), s.intSetting("identify_rate_limit_per_min", 30)) {
		w.Header().Set("Retry-After", "60")
		s.fail(w, r, http.StatusTooManyRequests, "rate limit exceeded")
		return
	}
	if !s.acquire(r.Context()) {
		return
	}
	defer s.release()
	data, err := readUploadImage(w, r, "image")
	if errors.Is(err, errImageTooLarge) {
		s.fail(w, r, http.StatusBadRequest, "image is too large")
		return
	}
	if errors.Is(err, errNotImage) {
		s.fail(w, r, http.StatusBadRequest, "file is not an image")
		return
	}
	if err != nil {
		s.fail(w, r, http.StatusBadRequest, "image is required")
		return
	}
	jpg, wpx, hpx, err := face.DecodeBytes(data)
	if err != nil {
		s.fail(w, r, http.StatusBadRequest, "file is not an image")
		return
	}
	dets, err := s.face.DetectAll(jpg)
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to detect faces")
		return
	}
	if len(dets) > 20 {
		s.fail(w, r, http.StatusUnprocessableEntity, "too many faces (max 20)")
		return
	}

	out := make([]dto.Face, 0, len(dets))
	results := make([]identifyDTO, 0, len(dets))
	for _, d := range dets {
		s.metrics.inc("identify_faces_total")
		res := s.matchFace(d.Descriptor[:], "api", reqID(r))
		results = append(results, res)
		out = append(out, dto.Face{
			Box:   dto.Box{X: d.Box.X, Y: d.Box.Y, W: d.Box.W, H: d.Box.H},
			Match: res.Match, PersonID: res.PersonID, Distance: res.Distance, Status: res.Status,
		})
	}
	reviews := s.captureReviews(dets, results, s.normalizedJPEGs(data, dets))
	for i, res := range results {
		faceResp := dto.Face{Box: dto.Box{X: dets[i].Box.X, Y: dets[i].Box.Y, W: dets[i].Box.W, H: dets[i].Box.H}, Match: res.Match, PersonID: res.PersonID, Distance: res.Distance, Status: res.Status}
		s.auditIdentify(r, "api", reviews[i], res, faceResp)
	}
	s.notifyDashboard()
	writeJSON(w, http.StatusOK, dto.FacesResponse{
		Width: wpx, Height: hpx, Faces: out, RequestID: reqID(r),
	})
}

func (s *Server) matchFace(desc []float32, _ string, requestID string) identifyDTO {
	emb, _ := store.EncodeEmbedding(desc)
	m, err := s.st.Nearest(emb)
	status := "UNKNOWN"
	match := ""
	dist := 0.0
	pid := ""
	logPID := ""
	if err == nil {
		dist = m.Distance
		logPID = m.PersonID // kandidat terdekat tetap dicatat untuk statistik validasi
		if m.Distance <= s.threshold() {
			status, match, pid = "MATCH", m.Name, m.PersonID
		}
	}
	s.metrics.inc("identify_status_" + status)
	return identifyDTO{CandidateID: logPID, Match: match, PersonID: pid, Distance: dist, Status: status, RequestID: requestID}
}
