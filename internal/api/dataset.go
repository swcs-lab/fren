package api

import (
	"encoding/json"
	"errors"
	stdhtml "html"
	"html/template"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/viant/sqlite-vec/vector"

	"sawang-face-recognition/internal/api/dto"
	"sawang-face-recognition/internal/face"
	"sawang-face-recognition/internal/store"
)

func toPersonDTO(p store.Person) dto.Person {
	photo := ""
	if p.Photo != "" {
		photo = "/media/" + p.ID
	}
	return dto.Person{ID: p.ID, Name: p.Name, Vectors: p.Vectors, Matches: p.Matches, PhotoURL: photo, Created: p.CreatedAt.Format(time.RFC3339)}
}

// enroll godoc
// @Summary Enroll person
// @Description Store a person and vectors; only the first photo is kept.
// @Tags persons
// @Accept multipart/form-data
// @Produce json
// @Param name formData string true "person name"
// @Param image formData file true "one or more images (exactly one face each)"
// @Success 201 {object} dto.Person
// @Failure 400 {object} dto.Error
// @Failure 409 {object} dto.Error
// @Failure 422 {object} dto.Error
// @Security ApiKeyAuth
// @Router /persons [post]
func (s *Server) enroll(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil { //nolint:gosec // body dibatasi
		s.fail(w, r, http.StatusBadRequest, "invalid upload")
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 64 {
		s.fail(w, r, http.StatusBadRequest, "name is required (1..64 characters)")
		return
	}
	if _, err := s.st.PersonByName(name); err == nil {
		s.fail(w, r, http.StatusConflict, "name already exists")
		return
	}
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		s.fail(w, r, http.StatusBadRequest, "at least one image is required")
		return
	}
	var embeddings [][]byte
	var photoPath string
	for i, fh := range files {
		emb, jpg, err := s.embedUpload(fh)
		if err != nil {
			s.fail(w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		embeddings = append(embeddings, emb)
		if i == 0 {
			photoPath = filepath.Join(s.cfg.PhotosDir(), uuid.Must(uuid.NewV7()).String()+".jpg")
			if err := os.WriteFile(photoPath, jpg, 0o600); err != nil { //nolint:gosec // path dibuat server
				s.fail(w, r, http.StatusInternalServerError, "failed to save photo")
				return
			}
		}
	}
	id, err := s.st.CreatePerson(name, photoPath, embeddings)
	if err != nil {
		if photoPath != "" {
			_ = os.Remove(photoPath) //nolint:gosec // path dibuat server
		}
		s.fail(w, r, http.StatusInternalServerError, "failed to save person")
		return
	}
	p, _ := s.st.GetPerson(id)
	s.metrics.inc("person_enrolled_total")
	s.notifyDashboard()
	writeJSON(w, http.StatusCreated, toPersonDTO(p))
}

func (s *Server) embedUpload(fh *multipart.FileHeader) ([]byte, []byte, error) {
	f, err := fh.Open()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, maxUploadBytes))
	if err != nil {
		return nil, nil, err
	}
	w, h, err := imageSize(data)
	if err != nil {
		return nil, nil, errors.New("file is not an image")
	}
	if w*h > maxPixels {
		return nil, nil, errors.New("image is too large")
	}
	jpg, _, _, err := face.DecodeBytes(data)
	if err != nil {
		return nil, nil, err
	}
	det, err := s.face.DetectSingle(jpg)
	if err != nil {
		return nil, nil, errors.New("exactly one face is required")
	}
	emb, err := store.EncodeEmbedding(det.Descriptor[:])
	return emb, jpg, err
}

// addPersonImages godoc
// @Summary Add reference images (vectors) to a person
// @Tags persons
// @Accept multipart/form-data
// @Produce json
// @Param id path string true "person id"
// @Param image formData file true "satu atau lebih gambar"
// @Success 200 {object} dto.Person
// @Failure 404 {object} dto.Error
// @Failure 422 {object} dto.Error
// @Security ApiKeyAuth
// @Router /person/{id}/images [post]
func (s *Server) addPersonImages(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, http.StatusNotFound, "person not found")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil { //nolint:gosec // body dibatasi
		s.fail(w, r, http.StatusBadRequest, "invalid upload")
		return
	}
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		s.fail(w, r, http.StatusBadRequest, "at least one image is required")
		return
	}
	var embeddings [][]byte
	for _, fh := range files {
		emb, _, err := s.embedUpload(fh)
		if err != nil {
			s.fail(w, r, http.StatusUnprocessableEntity, err.Error())
			return
		}
		embeddings = append(embeddings, emb)
	}
	if err := s.st.AddVectors(p.ID, embeddings); err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to save vectors")
		return
	}
	p, _ = s.st.GetPerson(p.ID)
	s.notifyDashboard()
	writeJSON(w, http.StatusOK, toPersonDTO(p))
}

// listPersons godoc
// @Summary List people (paginated)
// @Tags persons
// @Produce json
// @Param page query int false "page" default(1)
// @Param per_page query int false "page size" default(20)
// @Param q query string false "search name"
// @Success 200 {object} dto.PersonPage
// @Security ApiKeyAuth
// @Router /persons [get]
func (s *Server) listPersons(w http.ResponseWriter, r *http.Request) {
	page, size := pageParams(r, s.pageSize())
	items, total, err := s.st.ListPersons(page, size, strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to read data")
		return
	}
	out := make([]dto.Person, 0, len(items))
	for _, p := range items {
		out = append(out, toPersonDTO(p))
	}
	writeJSON(w, http.StatusOK, dto.PersonPage{Data: out, Page: page, PerPage: size, Total: total})
}

// deletePerson godoc
// @Summary Delete person
// @Tags persons
// @Param id path string true "person id"
// @Success 204
// @Failure 404 {object} dto.Error
// @Security ApiKeyAuth
// @Router /person/{id} [delete]
func (s *Server) deletePerson(w http.ResponseWriter, r *http.Request) {
	photo, err := s.st.DeletePerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, http.StatusNotFound, "person not found")
		return
	}
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to delete")
		return
	}
	if photo != "" {
		_ = os.Remove(photo) //nolint:gosec // path dari DB, dibuat server
	}
	s.notifyDashboard()
	w.WriteHeader(http.StatusNoContent)
}

// getPerson godoc
// @Summary Get person detail
// @Tags persons
// @Produce json
// @Param id path string true "person id"
// @Success 200 {object} dto.Person
// @Failure 401 {object} dto.Error
// @Failure 404 {object} dto.Error
// @Security ApiKeyAuth
// @Router /person/{id} [get]
func (s *Server) getPerson(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.fail(w, r, http.StatusNotFound, "person not found")
		return
	}
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to read data")
		return
	}
	writeJSON(w, http.StatusOK, toPersonDTO(p))
}

type patchPersonBody struct {
	Name *string `json:"name"`
}

// patchPerson godoc
// @Summary Rename person
// @Description Rename a person. Duplicate names (case-insensitive) are rejected.
// @Tags persons
// @Accept json
// @Produce json
// @Param id path string true "person id"
// @Param payload body patchPersonBody true "new name"
// @Success 200 {object} dto.Person
// @Failure 400 {object} dto.Error
// @Failure 401 {object} dto.Error
// @Failure 404 {object} dto.Error
// @Failure 409 {object} dto.Error
// @Failure 422 {object} dto.Error
// @Security ApiKeyAuth
// @Router /person/{id} [patch]
func (s *Server) patchPerson(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var body patchPersonBody
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		s.fail(w, r, http.StatusUnprocessableEntity, "invalid json body")
		return
	}
	if body.Name == nil {
		s.fail(w, r, http.StatusUnprocessableEntity, "name is required")
		return
	}
	name := strings.TrimSpace(*body.Name)
	if name == "" || len(name) > 64 {
		s.fail(w, r, http.StatusUnprocessableEntity, "name must be 1..64 characters")
		return
	}
	if existing, err := s.st.PersonByName(name); err == nil && existing.ID != id {
		s.fail(w, r, http.StatusConflict, "name already exists")
		return
	}
	if err := s.st.RenamePerson(id, name); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			s.fail(w, r, http.StatusNotFound, "person not found")
			return
		}
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			s.fail(w, r, http.StatusConflict, "name already exists")
			return
		}
		s.fail(w, r, http.StatusInternalServerError, "failed to update")
		return
	}
	p, err := s.st.GetPerson(id)
	if err != nil {
		s.fail(w, r, http.StatusInternalServerError, "failed to read data")
		return
	}
	s.notifyDashboard()
	writeJSON(w, http.StatusOK, toPersonDTO(p))
}

func (s *Server) pageDataset(w http.ResponseWriter, r *http.Request) {
	page := dtPage(r)
	size := dtSize(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	items, total, err := s.st.ListPersons(page, size, q)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	rows := make([]dtRow, 0, len(items))
	for _, p := range items {
		id := url.PathEscape(p.ID)
		action := actionRow(
			actionLink("/dataset/"+id, "View vectors", iconVectors, ""),
			actionLink("/dataset/"+id+"/edit", "Edit name", iconPencil, ""),
			string(confirmForm("/dataset/"+id+"/delete", "Delete person?",
				"\""+p.Name+"\" with "+strconv.Itoa(p.Vectors)+" vectors and the photo will be permanently deleted.", "Delete person")),
		)
		rows = append(rows, dtRow{Action: action, Cells: []template.HTML{
			safeHTML(stdhtml.EscapeString(p.Name)),            //nolint:gosec // escaped
			safeHTML(strconv.Itoa(p.Vectors)),                 //nolint:gosec // angka
			safeHTML(strconv.Itoa(p.Matches)),                 //nolint:gosec // angka
			safeHTML(p.CreatedAt.Format("02 Jan 2006 15:04")), //nolint:gosec // timestamp
		}})
	}
	data := s.base("Dataset", "dataset")
	dt := buildDT("dt-dataset", "/dataset", "Search name", q, "/dataset", []string{"Name", "Vectors", "Matches", "Created"}, rows, page, size, total)
	dt.AddURL, dt.AddLabel = "/dataset/new", "Add person"
	dt.RefreshURL = "/dataset"
	dt.EmptyText = "No people yet. Add one with the + button above."
	if wantsDTJSON(r) {
		writeDTJSON(w, dt)
		return
	}
	data["DT"] = dt
	s.render(w, r, "dataset.html", data)
}

func (s *Server) deletePersonDash(w http.ResponseWriter, r *http.Request) {
	if photo, err := s.st.DeletePerson(r.PathValue("id")); err == nil && photo != "" {
		_ = os.Remove(photo) //nolint:gosec // path dari DB, dibuat server
	}
	s.notifyDashboard()
	http.Redirect(w, r, "/dataset", http.StatusSeeOther)
}

func (s *Server) deleteVectorDash(w http.ResponseWriter, r *http.Request) {
	personID := r.PathValue("id")
	if err := s.st.DeleteVector(personID, r.PathValue("vectorID")); err != nil && !errors.Is(err, store.ErrNotFound) {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.notifyDashboard()
	http.Redirect(w, r, "/dataset/"+url.PathEscape(personID), http.StatusSeeOther)
}

func (s *Server) pageDatasetNew(w http.ResponseWriter, r *http.Request) {
	data := s.base("Add person", "dataset")
	data["PageDescription"] = "Add a new person together with reference vectors from photos."
	data["Breadcrumbs"] = []crumb{{"Dashboard", "/dashboard"}, {"Dataset", "/dataset"}}
	data["Action"] = "/dataset/new"
	data["Error"] = r.URL.Query().Get("error")
	s.render(w, r, "dataset-new.html", data)
}

// createPersonDash: form dashboard, bukan API. Validasi bentuk di sini, pemrosesan di embedUpload.
func (s *Server) createPersonDash(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil { //nolint:gosec // body dibatasi
		redirectDatasetError(w, r, "invalid")
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 64 {
		redirectDatasetError(w, r, "name")
		return
	}
	if _, err := s.st.PersonByName(name); err == nil {
		redirectDatasetError(w, r, "duplicate")
		return
	}
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		redirectDatasetError(w, r, "image")
		return
	}
	var embeddings [][]byte
	var photoPath string
	for i, fh := range files {
		emb, jpg, err := s.embedUpload(fh)
		if err != nil {
			s.removePhoto(photoPath)
			redirectDatasetError(w, r, err.Error())
			return
		}
		embeddings = append(embeddings, emb)
		if i == 0 {
			photoPath = filepath.Join(s.cfg.PhotosDir(), uuid.Must(uuid.NewV7()).String()+".jpg")
			if err := os.WriteFile(photoPath, jpg, 0o600); err != nil { //nolint:gosec // path dibuat server
				redirectDatasetError(w, r, "photo")
				return
			}
		}
	}
	if _, err := s.st.CreatePerson(name, photoPath, embeddings); err != nil {
		s.removePhoto(photoPath)
		redirectDatasetError(w, r, "save")
		return
	}
	s.metrics.inc("person_enrolled_total")
	s.notifyDashboard()
	http.Redirect(w, r, "/dataset", http.StatusSeeOther)
}

func (s *Server) removePhoto(path string) {
	if path != "" {
		_ = os.Remove(path) //nolint:gosec // path dibuat server
	}
}

// redirectDatasetError mengirim pesan asli (bukan kode) sebagai query, template yang meng-escape.
func redirectDatasetError(w http.ResponseWriter, r *http.Request, msg string) {
	http.Redirect(w, r, "/dataset/new?error="+url.QueryEscape(msg), http.StatusSeeOther)
}

func (s *Server) pageDatasetEdit(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "The person you want to edit no longer exists.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	s.renderDatasetEdit(w, r, p, r.URL.Query().Get("error"))
}

func (s *Server) renderDatasetEdit(w http.ResponseWriter, r *http.Request, p store.Person, msg string) {
	data := s.base("Edit person", "dataset")
	data["PageDescription"] = "Ganti nama person. Vektor dan foto tidak berubah."
	data["Breadcrumbs"] = []crumb{{"Dashboard", "/dashboard"}, {"Dataset", "/dataset"}}
	data["Action"] = "/dataset/" + url.PathEscape(p.ID) + "/edit"
	data["PersonID"] = p.ID
	data["Name"] = p.Name
	data["Error"] = msg
	s.render(w, r, "dataset-edit.html", data)
}

func (s *Server) renamePersonDash(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "Person not found.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	name := strings.TrimSpace(r.FormValue("name"))
	if name == "" || len(name) > 64 {
		s.renderDatasetEdit(w, r, p, "Name is required, 1 to 64 characters.")
		return
	}
	if name != p.Name {
		if other, err := s.st.PersonByName(name); err == nil && other.ID != p.ID {
			s.renderDatasetEdit(w, r, p, "The name \""+name+"\" is already used by another person.")
			return
		}
		if err := s.st.RenamePerson(p.ID, name); err != nil {
			s.renderDatasetEdit(w, r, p, "Failed to save the name.")
			return
		}
	}
	s.notifyDashboard()
	http.Redirect(w, r, "/dataset", http.StatusSeeOther)
}

func (s *Server) pagePerson(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "Person not found. It may have been removed from the dataset.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	vecs, _ := s.st.PersonVectors(p.ID)
	page := dtPage(r)
	size := dtSize(r)
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	var all []dtRow
	for _, v := range vecs {
		f, err := vector.DecodeEmbedding(v.Embedding)
		if err != nil {
			continue
		}
		parts := make([]string, 0, len(f))
		for _, x := range f {
			parts = append(parts, strconv.FormatFloat(float64(x), 'f', 4, 32))
		}
		values := strings.Join(parts, " ")
		if q != "" && !strings.Contains(v.ID, q) && !strings.Contains(values, q) {
			continue
		}
		all = append(all, dtRow{Action: actionRow(string(confirmForm("/dataset/"+url.PathEscape(p.ID)+"/vectors/"+url.PathEscape(v.ID)+"/delete",
			"Delete vector?", "One reference vector will be permanently deleted. The person and other vectors stay unchanged.", "Delete vector"))),
			Cells: []template.HTML{
				safeHTML(stdhtml.EscapeString(v.ID)),   //nolint:gosec // escaped
				safeHTML(stdhtml.EscapeString(values)), //nolint:gosec // escaped
			}})
	}
	items, total := paginate(all, page, size)
	photo := ""
	if p.Photo != "" {
		photo = "/media/" + p.ID
	}
	data := s.base(p.Name, "dataset")
	data["PageDescription"] = "Profile, validation summary, and embedding vectors."
	data["Breadcrumbs"] = []crumb{{"Dashboard", "/dashboard"}, {"Dataset", "/dataset"}}
	data["Person"] = p
	data["PhotoURL"] = photo
	dt := buildDT("dt-vectors", "/dataset/"+url.PathEscape(p.ID), "Search vector", q, "/dataset/"+url.PathEscape(p.ID), []string{"Vector ID", "Values (128)"}, items, page, size, total)
	dt.AddURL, dt.AddLabel = "/dataset/"+url.PathEscape(p.ID)+"/new-vector", "Add vector"
	dt.RefreshURL = "/dataset/" + url.PathEscape(p.ID)
	dt.EmptyText = "No vectors yet. Add one with the + button above."
	if wantsDTJSON(r) {
		writeDTJSON(w, dt)
		return
	}
	data["DT"] = dt
	s.render(w, r, "person.html", data)
}

func (s *Server) pageVectorNew(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "Person not found, cannot add vectors.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	back := "/dataset/" + url.PathEscape(p.ID)
	data := s.base("Add vector", "dataset")
	data["PageDescription"] = "Add reference vectors for " + p.Name + "."
	data["Breadcrumbs"] = []crumb{{"Dashboard", "/dashboard"}, {"Dataset", "/dataset"}, {p.Name, back}}
	data["Action"] = back + "/new-vector"
	data["BackURL"] = back
	data["Error"] = r.URL.Query().Get("error")
	s.render(w, r, "vector-new.html", data)
}

func (s *Server) createVectorDash(w http.ResponseWriter, r *http.Request) {
	p, err := s.st.GetPerson(r.PathValue("id"))
	if errors.Is(err, store.ErrNotFound) {
		s.notFound(w, r, "Person not found.", "/dataset", "Back to dataset")
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	back := "/dataset/" + url.PathEscape(p.ID)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil { //nolint:gosec // body dibatasi
		http.Redirect(w, r, back+"/new-vector?error="+url.QueryEscape("Invalid upload."), http.StatusSeeOther)
		return
	}
	files := r.MultipartForm.File["image"]
	if len(files) == 0 {
		http.Redirect(w, r, back+"/new-vector?error="+url.QueryEscape("Choose at least one photo."), http.StatusSeeOther)
		return
	}
	var embeddings [][]byte
	for _, fh := range files {
		emb, _, err := s.embedUpload(fh)
		if err != nil {
			http.Redirect(w, r, back+"/new-vector?error="+url.QueryEscape(err.Error()), http.StatusSeeOther)
			return
		}
		embeddings = append(embeddings, emb)
	}
	if err := s.st.AddVectors(p.ID, embeddings); err != nil {
		redirectDatasetError(w, r, "Failed to save vectors.")
		return
	}
	s.notifyDashboard()
	http.Redirect(w, r, back, http.StatusSeeOther)
}
