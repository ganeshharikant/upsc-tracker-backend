package subject

import (
	"errors"
	"time"
)

var (
	ErrNotFound       = errors.New("subject not found")
	ErrDuplicateName  = errors.New("subject name already exists")
	ErrForbidden      = errors.New("you do not own this subject")
	ErrValidation     = errors.New("invalid subject data")
)

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}

func (e *ValidationError) Unwrap() error {
	return ErrValidation
}

type Subject struct {
	ID        int64     `json:"id"`
	UserID    int64     `json:"user_id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
