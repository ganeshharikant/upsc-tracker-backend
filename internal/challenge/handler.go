package challenge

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

func (h *Handler) GetCurrent(w http.ResponseWriter, r *http.Request) {
	summary, err := h.svc.GetCurrent(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not load challenge")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"challenge": summary})
}
