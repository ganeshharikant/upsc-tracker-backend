package test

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

type submitRequest struct {
	TotalQuestions    *int     `json:"total_questions"`
	CorrectCount      *int     `json:"correct_count"`
	IncorrectCount    *int     `json:"incorrect_count"`
	UnattemptedCount  *int     `json:"unattempted_count"`
	MarksObtained     *float64 `json:"marks_obtained"`
	MistakeCategories []string `json:"mistake_categories"`
	Notes             *string  `json:"notes"`
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	items, err := h.svc.ListTests(r.Context(), u.ID)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not list test slots")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"tests": items})
}

func (h *Handler) SubmitAnalysis(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	slotID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || slotID <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_slot_id", "invalid slot id")
		return
	}

	var req submitRequest
	if err := httpx.DecodeJSON(r, &req, 64<<10); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "invalid JSON request body")
		return
	}

	analysis, err := h.svc.SubmitAnalysis(r.Context(), slotID, u.ID, SubmitInput{
		TotalQuestions:    req.TotalQuestions,
		CorrectCount:      req.CorrectCount,
		IncorrectCount:    req.IncorrectCount,
		UnattemptedCount:  req.UnattemptedCount,
		MarksObtained:     req.MarksObtained,
		MistakeCategories: req.MistakeCategories,
		Notes:             req.Notes,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		case errors.Is(err, ErrSlotNotFound):
			httpx.WriteError(w, http.StatusNotFound, "slot_not_found", "test slot not found")
		case errors.Is(err, ErrForbidden):
			httpx.WriteError(w, http.StatusForbidden, "forbidden", "you do not own this test slot")
		case errors.Is(err, ErrNotFinishedTest):
			httpx.WriteError(w, http.StatusConflict, "test_not_finished", "analysis can only be submitted after the test slot finishes")
		case errors.Is(err, ErrAnalysisSubmitted):
			httpx.WriteError(w, http.StatusConflict, "analysis_already_submitted", "test analysis has already been submitted and cannot be edited")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not submit test analysis")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"analysis": analysis})
}
