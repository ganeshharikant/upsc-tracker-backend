package auth

import (
	"errors"
	"net/http"
	"time"

	"upsc-tracker-backend/internal/httpx"
)

type Handler struct {
	svc          *Service
	cookieSecure bool
}

func NewHandler(svc *Service, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

type registerRequest struct {
	Email          string `json:"email"`
	Username       string `json:"username"`
	Password       string `json:"password"`
	InvitationCode string `json:"invitation_code"`
}

type loginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type userResponse struct {
	User User `json:"user"`
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := httpx.DecodeJSON(r, &req, 64<<10); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "invalid JSON request body")
		return
	}

	user, err := h.svc.Register(r.Context(), req.Email, req.Username, req.Password, req.InvitationCode)
	if err != nil {
		switch {
		case errors.Is(err, ErrValidation):
			httpx.WriteError(w, http.StatusBadRequest, "validation_error", err.Error())
		case errors.Is(err, ErrInvalidInvite):
			httpx.WriteError(w, http.StatusBadRequest, "invalid_invitation", "invitation code is invalid")
		case errors.Is(err, ErrInviteUsed):
			httpx.WriteError(w, http.StatusConflict, "invitation_used", "invitation code has already been used")
		case errors.Is(err, ErrInviteExpired):
			httpx.WriteError(w, http.StatusBadRequest, "invitation_expired", "invitation code has expired")
		case errors.Is(err, ErrInviteEmailMismatch):
			httpx.WriteError(w, http.StatusBadRequest, "invitation_email_mismatch", "email does not match the invitation")
		case errors.Is(err, ErrChallengeFull):
			httpx.WriteError(w, http.StatusForbidden, "challenge_full", "challenge participant limit has been reached")
		case errors.Is(err, ErrUsernameTaken):
			httpx.WriteError(w, http.StatusConflict, "username_taken", "username is already in use")
		case errors.Is(err, ErrEmailTaken):
			httpx.WriteError(w, http.StatusConflict, "email_taken", "email is already registered")
		default:
			httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not complete registration")
		}
		return
	}

	httpx.WriteJSON(w, http.StatusCreated, userResponse{User: user})
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := httpx.DecodeJSON(r, &req, 64<<10); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid_request", "invalid JSON request body")
		return
	}

	user, token, expiresAt, err := h.svc.Login(r.Context(), req.Username, req.Password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			httpx.WriteError(w, http.StatusUnauthorized, "invalid_credentials", "invalid username or password")
			return
		}
		httpx.WriteError(w, http.StatusInternalServerError, "internal_error", "could not complete login")
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expiresAt,
		MaxAge:   int(time.Until(expiresAt).Seconds()),
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
	})

	httpx.WriteJSON(w, http.StatusOK, userResponse{User: user})
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(SessionCookieName); err == nil && cookie.Value != "" {
		_ = h.svc.Logout(r.Context(), cookie.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(0, 0).UTC(),
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cookieSecure,
	})

	w.WriteHeader(http.StatusNoContent)
}
