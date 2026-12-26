package ranking

import (
	"net/http"

	"upsc-tracker-backend/internal/httpx"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Weekly(w http.ResponseWriter, r *http.Request) {
	sortBy := r.URL.Query().Get("sort")
	lb, err := h.svc.Weekly(r.Context(), sortBy)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not compute weekly leaderboard")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"leaderboard": lb})
}

func (h *Handler) History(w http.ResponseWriter, r *http.Request) {
	sortBy := r.URL.Query().Get("sort")
	weeks, err := h.svc.History(r.Context(), sortBy)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not load weekly history")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"weeks": weeks})
}
