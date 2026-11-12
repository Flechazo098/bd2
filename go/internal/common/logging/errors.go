package logging

import (
	"errors"
	"log/slog"
)

// ErrorAttributes keeps diagnostic context when an error crosses a transport boundary.
func ErrorAttributes(err error) []slog.Attr {
	attrs := []slog.Attr{slog.Any("error", err)}
	var diagnostic interface {
		DiagnosticAttributes() []slog.Attr
		DiagnosticCause() error
	}
	if errors.As(err, &diagnostic) {
		attrs[0] = slog.Any("error", diagnostic.DiagnosticCause())
		attrs = append(attrs, diagnostic.DiagnosticAttributes()...)
	}
	return attrs
}
