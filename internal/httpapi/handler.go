package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"ceramic-glaze-retention/internal/domain"
	"ceramic-glaze-retention/internal/service"
)

type Handler struct {
	svc *service.Service
}

func NewHandler(svc *service.Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) RegisterRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/api/formula-versions", h.handleCreateFormulaVersion)
	mux.HandleFunc("/api/formula-versions/publish", h.handlePublishFormulaVersion)
	mux.HandleFunc("/api/formula-versions/current", h.handleGetCurrentFormulaVersions)
	mux.HandleFunc("/api/batches", h.handleCreateBatch)
	mux.HandleFunc("/api/batches/samples", h.handleAddSampleBottle)
	mux.HandleFunc("/api/batches/firing-records", h.handleRecordFiring)
	mux.HandleFunc("/api/batches/submit-review", h.handleSubmitReview)
	mux.HandleFunc("/api/batches/conclusion", h.handleConcludeReview)
	mux.HandleFunc("/api/batches/conclusions", h.handleListConclusions)
	mux.HandleFunc("/api/conclusions/revoke", h.handleRevokeConclusion)
	mux.HandleFunc("/api/pending-batches", h.handlePendingBatches)
}

func writeJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(data)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, errorResponse{Error: err.Error()})
}

func decodeJSON(r *http.Request, v interface{}) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err == nil {
			return errTrailingJSON
		}
		return err
	}
	return nil
}

func writeServiceError(w http.ResponseWriter, err error) {
	status := http.StatusBadRequest
	switch {
	case errors.Is(err, domain.ErrFormulaVersionNotFound),
		errors.Is(err, domain.ErrBatchNotFound),
		errors.Is(err, domain.ErrSampleBottleNotFound),
		errors.Is(err, domain.ErrConclusionNotFound):
		status = http.StatusNotFound
	case errors.Is(err, domain.ErrFormulaVersionNotPublished),
		errors.Is(err, domain.ErrFormulaVersionAlreadyPublished),
		errors.Is(err, domain.ErrFormulaVersionAlreadySuperseded),
		errors.Is(err, domain.ErrBatchStatusNotAllowed),
		errors.Is(err, domain.ErrSampleBottleBatchMismatch),
		errors.Is(err, domain.ErrSampleBottleCodeExists),
		errors.Is(err, domain.ErrRequiredZonesNotSatisfied),
		errors.Is(err, domain.ErrConclusionAlreadyRevoked),
		errors.Is(err, domain.ErrActiveConclusionExists):
		status = http.StatusConflict
	}
	writeError(w, status, err)
}

func (h *Handler) handleCreateFormulaVersion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	var req createFormulaVersionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	fv, err := h.svc.CreateFormulaVersion(req.FormulaName, req.Description, req.RequiredZones)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, fv)
}

func (h *Handler) handlePublishFormulaVersion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	var req publishFormulaVersionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	fv, err := h.svc.PublishFormulaVersion(req.ID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, fv)
}

func (h *Handler) handleGetCurrentFormulaVersions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	current := h.svc.GetCurrentFormulaVersions()
	writeJSON(w, http.StatusOK, current)
}

func (h *Handler) handleCreateBatch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	var req createBatchRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	batch, err := h.svc.CreateBatch(req.FormulaVersionID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, batch)
}

func (h *Handler) handleAddSampleBottle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, http.StatusBadRequest, errMissingBatchID)
		return
	}
	var req addSampleBottleRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	bottle, err := h.svc.AddSampleBottle(batchID, req.Code)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, bottle)
}

func (h *Handler) handleRecordFiring(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, http.StatusBadRequest, errMissingBatchID)
		return
	}
	var req recordFiringRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	result, ok := convertFireResult(req.Result)
	if !ok {
		writeError(w, http.StatusBadRequest, errInvalidFireResult)
		return
	}
	record, err := h.svc.RecordFiring(batchID, req.BottleID, req.Zone, req.Temperature, result)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, record)
}

func (h *Handler) handleSubmitReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, http.StatusBadRequest, errMissingBatchID)
		return
	}
	batch, err := h.svc.SubmitReview(batchID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, batch)
}

func (h *Handler) handleConcludeReview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, http.StatusBadRequest, errMissingBatchID)
		return
	}
	var req concludeReviewRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	concl, err := h.svc.ConcludeReview(batchID, req.Conclusion, req.Note, req.Reviewer)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, concl)
}

func (h *Handler) handleListConclusions(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	batchID := r.URL.Query().Get("batch_id")
	if batchID == "" {
		writeError(w, http.StatusBadRequest, errMissingBatchID)
		return
	}
	conclusions, err := h.svc.ListConclusionsByBatch(batchID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, conclusions)
}

func (h *Handler) handleRevokeConclusion(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	var req revokeConclusionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	err := h.svc.RevokeConclusion(req.ConclusionID)
	if err != nil {
		writeServiceError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "revoked"})
}

func (h *Handler) handlePendingBatches(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, errMethodNotAllowed)
		return
	}
	summary := h.svc.GetPendingBatchesSummary()
	writeJSON(w, http.StatusOK, summary)
}

// 错误变量
var (
	errMethodNotAllowed  = &simpleError{"method not allowed"}
	errMissingBatchID    = &simpleError{"missing batch_id query parameter"}
	errInvalidFireResult = &simpleError{"invalid fire result, must be pass or fail"}
	errTrailingJSON      = &simpleError{"request body must contain exactly one JSON value"}
)

type simpleError struct {
	msg string
}

func (e *simpleError) Error() string { return e.msg }
