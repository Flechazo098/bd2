package session

import (
	"bd2server/internal/server/domain/command"
	"bd2server/internal/server/protocol/diagnostic"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/runtime/player"
	"errors"
	"fmt"
	"log/slog"
)

type requestFailure struct {
	account  string
	phase    string
	requests []slog.Attr
	count    int
	index    int
	cause    error
}

func (e *requestFailure) Error() string {
	return fmt.Sprintf("account_id=%s phase=%s request_count=%d request={%s}: %v", e.account, e.phase, e.count, slog.GroupValue(e.requests...), e.cause)
}
func (e *requestFailure) Unwrap() error          { return e.cause }
func (e *requestFailure) DiagnosticCause() error { return e.cause }
func (e *requestFailure) DiagnosticAttributes() []slog.Attr {
	attrs := []slog.Attr{slog.String("phase", e.phase), slog.Int("request_count", e.count)}
	if e.account != "" {
		attrs = append(attrs, slog.String("account_id", e.account))
	}
	if e.index >= 0 {
		attrs = append(attrs, slog.Int("batch_index", e.index))
	}
	attrs = append(attrs, slog.Any("request", slog.GroupValue(e.requests...)))
	var gameError *command.GameError
	if errors.As(e.cause, &gameError) {
		attrs = append(attrs, slog.Int("packet_code", gameError.PacketCode), slog.Int("error_type", gameError.ErrorType))
	}
	return attrs
}

func phaseRequestError(account string, requests []player.Request, phase string, cause error) error {
	failure := &requestFailure{account: account, phase: phase, count: len(requests), index: -1, cause: cause}
	var failed *command.RequestError
	if errors.As(cause, &failed) {
		if failed.Stage != "" {
			failure.phase = failed.Stage
		}
		for index, request := range requests {
			sequence, _, _ := wire.Varint(request.Body, 1)
			if request.Path == failed.Path && sequence == failed.Sequence {
				failure.index = index
				failure.requests = []slog.Attr{slog.Any("failed", diagnostic.Request(request.Path, request.Body))}
				return failure
			}
		}
	}
	const limit = 4
	for index, request := range requests[:min(len(requests), limit)] {
		failure.requests = append(failure.requests, slog.Any(fmt.Sprint(index), diagnostic.Request(request.Path, request.Body)))
	}
	if len(requests) > limit {
		failure.requests = append(failure.requests, slog.Bool("truncated", true))
	}
	return failure
}
