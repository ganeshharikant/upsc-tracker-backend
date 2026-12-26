package user

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"upsc-tracker-backend/internal/auth"
	"upsc-tracker-backend/internal/httpx"
)

const MaxAvatarBytes = 1 << 20 // 1 MB

type Profile struct {
	ID        int64     `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	HasAvatar bool      `json:"has_avatar"`
	AvatarURL *string   `json:"avatar_url"`
	CreatedAt time.Time `json:"created_at"`
}

type Handler struct {
	repo Repository
}

func NewHandler(repo Repository) *Handler {
	return &Handler{repo: repo}
}

func toProfile(u auth.User) Profile {
	var avatarURL *string
	if u.HasAvatar {
		url := fmt.Sprintf("/api/v1/users/%d/avatar", u.ID)
		avatarURL = &url
	}
	return Profile{
		ID:        u.ID,
		Username:  u.Username,
		Email:     u.Email,
		Role:      u.Role,
		HasAvatar: u.HasAvatar,
		AvatarURL: avatarURL,
		CreatedAt: u.CreatedAt,
	}
}

func (h *Handler) GetMe(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"user": toProfile(u)})
}

func (h *Handler) UploadMyAvatar(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}
	h.handleAvatarUpload(w, r, u.ID)
}

func (h *Handler) UploadUserAvatar(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}

	targetID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || targetID <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_user_id", "invalid user id")
		return
	}

	if targetID != u.ID {
		httpx.WriteError(w, http.StatusForbidden, "forbidden", "you cannot change another user's profile picture")
		return
	}

	h.handleAvatarUpload(w, r, u.ID)
}

func (h *Handler) handleAvatarUpload(w http.ResponseWriter, r *http.Request, userID int64) {
	r.Body = http.MaxBytesReader(w, r.Body, MaxAvatarBytes+64*1024)
	if err := r.ParseMultipartForm(MaxAvatarBytes + 64*1024); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			httpx.WriteError(w, http.StatusRequestEntityTooLarge, "avatar_too_large", "profile picture must be 1 MB or smaller")
			return
		}
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "multipart form upload with 'avatar' file is required")
		return
	}

	file, _, err := r.FormFile("avatar")
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "missing_avatar", "multipart field 'avatar' is required")
		return
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, MaxAvatarBytes+1))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_avatar", "could not read uploaded file")
		return
	}
	if len(data) == 0 {
		httpx.WriteError(w, http.StatusBadRequest, "empty_avatar", "uploaded file is empty")
		return
	}
	if len(data) > MaxAvatarBytes {
		httpx.WriteError(w, http.StatusRequestEntityTooLarge, "avatar_too_large", "profile picture must be 1 MB or smaller")
		return
	}

	contentType := detectImageContentType(data)
	if contentType == "" {
		httpx.WriteError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", "profile picture must be JPEG, PNG, or WebP")
		return
	}

	if err := h.repo.UpsertAvatar(r.Context(), userID, contentType, data); err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not save profile picture")
		return
	}

	avatarURL := fmt.Sprintf("/api/v1/users/%d/avatar", userID)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"avatar_url":   avatarURL,
		"content_type": contentType,
	})
}

func (h *Handler) GetMyAvatar(w http.ResponseWriter, r *http.Request) {
	u, ok := auth.UserFromContext(r.Context())
	if !ok {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized", "authentication is required")
		return
	}
	h.serveAvatar(w, r, u.ID)
}

func (h *Handler) GetUserAvatar(w http.ResponseWriter, r *http.Request) {
	targetID, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || targetID <= 0 {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_user_id", "invalid user id")
		return
	}
	h.serveAvatar(w, r, targetID)
}

func (h *Handler) serveAvatar(w http.ResponseWriter, r *http.Request, userID int64) {
	avatar, err := h.repo.GetAvatar(r.Context(), userID)
	if err != nil {
		if errors.Is(err, ErrAvatarNotFound) {
			httpx.WriteError(w, http.StatusNotFound, "avatar_not_found", "profile picture not found")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not load profile picture")
		return
	}

	w.Header().Set("Content-Type", avatar.ContentType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(avatar.Data)
}

func detectImageContentType(data []byte) string {
	ct := http.DetectContentType(data)
	switch ct {
	case "image/jpeg", "image/png", "image/webp":
		return ct
	default:
		return ""
	}
}
