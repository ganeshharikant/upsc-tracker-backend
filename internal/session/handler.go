package session

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"upsc-tracker-backend/internal/auth"
	"upsc-tracker-backend/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

type startSlotRequest struct {
	SlotType           string  `json:"slot_type"`
	SubjectID          *int64  `json:"subject_id"`
	Title              *string `json:"title"`
	MaxDurationSeconds int     `json:"max_duration_seconds"`
}

type pauseRequest struct {
	Reason string `json:"reason"`
}

type stopRequest struct {
	QuestionsAttempted *int `json:"questions_attempted"`
}

func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	var req startSlotRequest
	if err := httpx.DecodeJSON(r, &req, 32<<10); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "invalid JSON request body")
		return
	}

	slot, err := h.svc.Start(r.Context(), u.ID, StartInput{
		SlotType:           req.SlotType,
		SubjectID:          req.SubjectID,
		Title:              req.Title,
		MaxDurationSeconds: req.MaxDurationSeconds,
	})
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"slot": slot})
}

func (h *Handler) GetActive(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	slot, err := h.svc.GetActive(r.Context(), u.ID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"slot": slot})
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_slot_id", "invalid slot id")
		return
	}

	slot, err := h.svc.GetByID(r.Context(), id, u.ID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"slot": slot})
}

func (h *Handler) Pause(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_slot_id", "invalid slot id")
		return
	}

	var req pauseRequest
	if r.ContentLength > 0 {
		_ = httpx.DecodeJSON(r, &req, 8<<10)
	}

	slot, err := h.svc.Pause(r.Context(), id, u.ID, req.Reason)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"slot": slot})
}

func (h *Handler) Resume(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_slot_id", "invalid slot id")
		return
	}

	slot, err := h.svc.Resume(r.Context(), id, u.ID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"slot": slot})
}

func (h *Handler) Heartbeat(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_slot_id", "invalid slot id")
		return
	}

	slot, err := h.svc.Heartbeat(r.Context(), id, u.ID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"slot": slot})
}

func (h *Handler) Stop(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_slot_id", "invalid slot id")
		return
	}

	var req stopRequest
	if r.ContentLength > 0 {
		if err := httpx.DecodeJSON(r, &req, 8<<10); err != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "invalid JSON request body")
			return
		}
	}

	slot, err := h.svc.Stop(r.Context(), id, u.ID, req.QuestionsAttempted)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"slot": slot})
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, ErrSubjectNotFound):
		httpx.WriteError(w, http.StatusBadRequest, "invalid_subject", "selected subject was not found")
	case errors.Is(err, ErrActiveSlotExists):
		httpx.WriteError(w, http.StatusConflict, "active_slot_exists", "an active slot is already running or paused")
	case errors.Is(err, ErrTestPauseForbidden):
		httpx.WriteError(w, http.StatusBadRequest, "test_pause_forbidden", "test slots cannot be paused or resumed")
	case errors.Is(err, ErrInvalidTransition):
		httpx.WriteError(w, http.StatusConflict, "invalid_transition", "slot cannot transition from its current state")
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, http.StatusForbidden, "forbidden", "you do not own this slot")
	case errors.Is(err, ErrSlotNotFound):
		httpx.WriteError(w, http.StatusNotFound, "slot_not_found", "slot not found")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "slot operation failed")
	}
}
