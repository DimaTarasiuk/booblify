package service

import (
	"errors"
	"log/slog"

	"chat.com/internal/repository"
)

var (
	ErrNotFound = errors.New("not found")
	ErrConflict = errors.New("conflict")
)

func mapRepoErr(err error) error {
	if err == nil {
		return nil
	}
	switch {
	case errors.Is(err, repository.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, repository.ErrConflict):
		return ErrConflict
	case errors.Is(err, repository.ErrUsernameTaken):
		return ErrUsernameTaken
	default:
		slog.Error("unexpected repository error", "err", err)
		return err
	}
}
