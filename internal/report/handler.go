package report

import (
	"errors"
	"net/http"
	"strconv"

	"upsc-tracker-backend/internal/auth"
	"upsc-tracker-backend/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func parseOptionalUserID(r *http.Request) (*int64, error) {
	raw := r.URL.Query().Get("user_id")
	if raw == "" {
		return nil, nil
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		return nil, &ValidationError{Message: "user_id must be a positive integer"}
	}
	return &id, nil
}

func (h *Handler) Daily(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	targetID, err := parseOptionalUserID(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	rep, err := h.svc.Daily(r.Context(), u.ID, targetID, r.URL.Query().Get("date"))
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"report": rep})
}

func (h *Handler) Weekly(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	rep, err := h.svc.Weekly(r.Context(), u.ID, r.URL.Query().Get("week_start"))
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"report": rep})
}

func (h *Handler) Monthly(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	rep, err := h.svc.Monthly(r.Context(), u.ID, r.URL.Query().Get("month"))
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"report": rep})
}

func (h *Handler) Heatmap(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	targetID, err := parseOptionalUserID(r)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	rep, err := h.svc.Heatmap(r.Context(), u.ID, targetID)
	if err != nil {
		h.writeError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"heatmap": rep})
}

func (h *Handler) writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrValidation):
		httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
	case errors.Is(err, ErrParticipantNotFound):
		httpx.WriteError(w, http.StatusNotFound, "participant_not_found", "participant not found in challenge")
	default:
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not build report")
	}
}
