package handler

import (
	"log/slog"
	"net/http"

	"chat.com/internal/logging"
)

func loggingMask(value string) string {
	return logging.MaskID(value)
}

func writeInternal(w http.ResponseWriter, r *http.Request, err error) {
	if err != nil {
		slog.Error("internal server error", "err", err, "method", r.Method, "path", r.URL.Path)
	} else {
		slog.Error("internal server error", "method", r.Method, "path", r.URL.Path)
	}
	writeError(w, http.StatusInternalServerError, "internal server error")
}
