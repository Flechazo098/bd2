// Package transport owns the HTTP envelope and dispatches plaintext protobufs.
package transport

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"bd2server/internal/common/i18n"
	"bd2server/internal/common/logging"
	"bd2server/internal/server/domain/notice"
	"bd2server/internal/server/gateway/authconfig"
	"bd2server/internal/server/gateway/bootstrap"
	"bd2server/internal/server/protocol/wire"
	"bd2server/internal/server/resources/policy"
	"bd2server/internal/server/runtime/player"
	"bd2server/internal/server/storage/stateio"
)

type Envelope struct {
	PacketCode    int    `json:"packetCode"`
	ErrorType     int    `json:"errorType"`
	ErrorMessage  string `json:"errorMessage"`
	Length        int    `json:"length"`
	Data          string `json:"data"`
	ServerNowTime int64  `json:"serverNowTime"`
	Notify        string `json:"notify,omitempty"`
	IP            string `json:"ip,omitempty"`
}

// Reply is a decoded protobuf message; encryption belongs to the session layer.
type Reply struct {
	PacketCode int
	Data       []byte
	Notify     string
	Cookie     string
}

type Dispatcher interface {
	Dispatch(path string, request []byte) (Reply, error)
}

type RawReply struct {
	Body        []byte
	ContentType string
	Cookie      string
}

// RawDispatcher handles encrypted/session packets whose outer representation
// is not always an Envelope (BatchRequest returns a JSON array).
type RawDispatcher interface {
	DispatchRaw(ctx context.Context, path string, wireBody []byte, cookie string) (RawReply, error)
}

type Availability interface {
	BeginRequest() (done func(), ok bool)
	Ready() bool
}

type Bootstrap struct {
	Config  bootstrap.Config
	Now     func() time.Time
	Notices *notice.Board
	// LoginsClosed returns the title-screen message in the client's game
	// language (Define_LanguageType) while maintenance has closed new
	// logins, or "".
	LoginsClosed func(language uint64) string
	// Broadcast returns the server-wide Notify fields. An idle game client
	// only polls the plaintext /ServerNowTime, so maintenance warnings and
	// notice changes must ride on that reply too.
	Broadcast func() []byte
}

var ErrNotImplemented = errors.New("packet not implemented")

// ErrAccessCredentialInvalid distinguishes a rejected LoginUser bearer
// credential from an expired per-process game-session cookie.
var ErrAccessCredentialInvalid = errors.New("game access credential invalid")

// ErrGameSessionExpired tells the HTTP adapter that a syntactically valid
// game-session cookie no longer names a live session. A dedicated status and
// header let the client distinguish this condition from a transient network
// outage for both ordinary and batch requests; the server cannot encode a
// response with the per-session key after that key has been lost.
var ErrGameSessionExpired = errors.New("game session expired")

func (b Bootstrap) Dispatch(path string, request []byte) (Reply, error) {
	switch path {
	case "/MaintenanceInfo":
		closed := ""
		if b.LoginsClosed != nil {
			// MaintenanceInfoRequest.language_type=6.
			language, _, _ := wire.Varint(request, 6)
			closed = b.LoginsClosed(language)
		}
		data, err := bootstrap.Maintenance(b.Config.Version, b.Config.BundleVer, closed, request)
		return Reply{Data: data}, err
	case "/ServerInfo":
		return Reply{Data: bootstrap.ServerInfo(b.Config)}, nil
	case "/ServerNowTime":
		reply := Reply{Data: bootstrap.ServerNowTime(b.now())}
		if b.Broadcast != nil {
			if notify := b.Broadcast(); len(notify) != 0 {
				reply.Notify = base64.StdEncoding.EncodeToString(notify)
			}
		}
		return reply, nil
	case "/NoticeInfo":
		if b.Notices == nil {
			return Reply{}, nil
		}
		data, err := b.Notices.NoticeInfo(request, i18n.Fallback)
		return Reply{Data: data}, err
	default:
		return Reply{}, fmt.Errorf("%w: bootstrap path %s", ErrNotImplemented, path)
	}
}

func (b Bootstrap) now() time.Time {
	if b.Now != nil {
		return b.Now()
	}
	return time.Now()
}

type HTTP struct {
	Dispatcher            Dispatcher
	Raw                   RawDispatcher
	SessionActivity       func(cookie string)
	Logger                *slog.Logger
	Now                   func() time.Time
	Authentication        authconfig.Config
	AuthenticationHandler http.Handler
	ResourcePolicy        resourcepolicy.Public
	Availability          Availability
	InstanceID            string
	CommerceManifest      func() any
	RealtimeTickets       http.Handler
	StoryCheckpoints      http.Handler
	SpineRecordings       http.Handler
	ClientPatches         http.Handler
	// Console is the built-in administration website below /admin/.
	Console http.Handler
	// Compatibility is the launcher's view of what this server requires.
	Compatibility     func() any
	ClientAllowed     func(http.Header) bool
	UpdateFingerprint func() []byte
	// LoginsClosed refuses new game sessions during update maintenance.
	LoginsClosed func() bool
	// Releases serves published release manifests and files below /releases/.
	Releases http.Handler
}

func (h HTTP) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/StateCheckInfoJson", h.stateCheck)
	mux.HandleFunc("/game/StateCheckInfoJson", h.stateCheck)
	mux.HandleFunc("/auth/config", h.authenticationConfig)
	mux.HandleFunc("/client/resources", h.clientResources)
	mux.HandleFunc("/client/runtime", h.clientRuntime)
	mux.HandleFunc("/client/commerce", h.clientCommerce)
	if h.ClientPatches != nil {
		mux.Handle("/client/patches", h.ClientPatches)
	}
	if h.UpdateFingerprint != nil {
		mux.HandleFunc("GET /client/update-fingerprint", func(w http.ResponseWriter, r *http.Request) {
			raw := h.UpdateFingerprint()
			if len(raw) == 0 {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("Cache-Control", "no-store")
			_, _ = w.Write(raw)
		})
	}
	if h.Compatibility != nil {
		mux.HandleFunc("GET /client/compatibility", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			_ = json.NewEncoder(w).Encode(h.Compatibility())
		})
	}
	if h.StoryCheckpoints != nil {
		mux.Handle("/client/story-checkpoint", h.withCompatibility(h.withAvailability(h.StoryCheckpoints)))
	}
	if h.SpineRecordings != nil {
		mux.Handle("GET /client/spine-recordings/", h.withAvailability(h.SpineRecordings))
	}
	if h.RealtimeTickets != nil {
		mux.Handle("/client/realtime-ticket", h.withCompatibility(h.withAvailability(h.RealtimeTickets)))
	}
	if h.AuthenticationHandler != nil {
		mux.Handle("/auth/", h.withAvailability(h.AuthenticationHandler))
	}
	if h.Console != nil {
		mux.Handle("/admin", h.Console)
		mux.Handle("/admin/", h.Console)
	}
	if h.Releases != nil {
		mux.Handle("GET /releases/", h.Releases)
	}
	mux.HandleFunc("/logs", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	mux.HandleFunc("/game/", h.game)
	mux.HandleFunc("/livez", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = w.Write([]byte("ok\n"))
	})
	ready := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if h.Availability != nil && !h.Availability.Ready() {
			http.Error(w, "draining", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write([]byte("ready\n"))
	}
	mux.HandleFunc("/readyz", ready)
	mux.HandleFunc("/healthz", ready)
	return mux
}

func (h HTTP) withAvailability(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.Availability == nil {
			next.ServeHTTP(w, r)
			return
		}
		done, ok := h.Availability.BeginRequest()
		if !ok {
			h.reconnect(w, "rolling-restart")
			return
		}
		defer done()
		next.ServeHTTP(w, r)
	})
}

func (h HTTP) clientRuntime(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	status := "ready"
	if h.Availability != nil && !h.Availability.Ready() {
		status = "draining"
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(struct {
		Status       string `json:"status"`
		InstanceID   string `json:"instance_id"`
		RetryAfterMS int    `json:"retry_after_ms"`
	}{Status: status, InstanceID: h.InstanceID, RetryAfterMS: 1000})
}

func (h HTTP) clientResources(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		http.Error(w, "PUT required", http.StatusMethodNotAllowed)
		return
	}
	defer func() { _ = r.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(r.Body, 16<<10+1))
	if err != nil || len(body) > 16<<10 {
		http.Error(w, "resource selection too large", http.StatusRequestEntityTooLarge)
		return
	}
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.DisallowUnknownFields()
	var request struct {
		CDNMode string `json:"cdn_mode"`
	}
	if err := decoder.Decode(&request); err != nil {
		http.Error(w, "invalid resource selection", http.StatusBadRequest)
		return
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		http.Error(w, "invalid resource selection", http.StatusBadRequest)
		return
	}
	if request.CDNMode != resourcepolicy.ModeServer {
		http.Error(w, "cdn_mode must be server", http.StatusBadRequest)
		return
	}
	if h.ResourcePolicy.Mode == "" || h.ResourcePolicy.ServerDataURL == "" ||
		h.ResourcePolicy.GameDataURL == "" || h.ResourcePolicy.BundleVersion == "" ||
		h.ResourcePolicy.GameDataVersion == "" {
		http.Error(w, "resource policy unavailable", http.StatusServiceUnavailable)
		return
	}
	if request.CDNMode != h.ResourcePolicy.Mode {
		http.Error(w, "requested CDN mode is not enabled by this server", http.StatusConflict)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(h.ResourcePolicy)
}

func (h HTTP) authenticationConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "GET required", http.StatusMethodNotAllowed)
		return
	}
	if err := h.Authentication.Validate(); err != nil {
		http.Error(w, "authentication policy unavailable", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(h.Authentication.Public())
}

func (h HTTP) stateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST required", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{"country": "CN", "errorType": 0, "errorMessage": ""})
}

func (h HTTP) game(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	if h.Availability != nil {
		done, ok := h.Availability.BeginRequest()
		if !ok {
			h.reconnect(w, "rolling-restart")
			return
		}
		defer done()
	}
	if r.Method != http.MethodPut {
		http.Error(w, "PUT required", http.StatusMethodNotAllowed)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/game")
	if path == "" || path == "/" || strings.Contains(path[1:], "/") {
		http.NotFound(w, r)
		return
	}
	if h.Dispatcher == nil && h.Raw == nil {
		http.Error(w, "no dispatcher", http.StatusServiceUnavailable)
		return
	}
	defer func() { _ = r.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(r.Body, 8<<20+1))
	if err != nil || len(body) > 8<<20 {
		http.Error(w, "request too large", http.StatusRequestEntityTooLarge)
		return
	}
	bootstrapPacket := path == "/MaintenanceInfo" || path == "/ServerInfo" || path == "/ServerNowTime" || path == "/NoticeInfo"
	if !bootstrapPacket {
		if h.ClientAllowed != nil && !h.ClientAllowed(r.Header) {
			updateRequired(w)
			return
		}
		if path == "/LoginUser" && h.LoginsClosed != nil && h.LoginsClosed() {
			h.reconnect(w, "maintenance")
			return
		}
		if h.Raw == nil {
			h.logger().Info("packet needs session handler", "path", path)
			http.Error(w, "authenticated packet not yet implemented", http.StatusNotImplemented)
			return
		}
		reply, err := h.Raw.DispatchRaw(r.Context(), path, body, r.Header.Get("Cookie"))
		if err != nil {
			if errors.Is(err, ErrGameSessionExpired) {
				h.logRequestError(r.Context(), slog.LevelInfo, "game session expired", path, started, err)
				w.Header().Set("X-BD2-Session-Expired", "1")
				w.Header().Set("Cache-Control", "no-store")
				http.Error(w, "game session expired", http.StatusUnauthorized)
				return
			}
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return
			}
			if errors.Is(err, player.ErrMailboxFull) {
				h.logRequestError(r.Context(), slog.LevelWarn, "player command capacity exhausted", path, started, err)
				w.Header().Set("Retry-After", "1")
				http.Error(w, "player command capacity exhausted", http.StatusServiceUnavailable)
				return
			}
			if errors.Is(err, player.ErrClosed) || errors.Is(err, player.ErrUnavailable) {
				h.logRequestError(r.Context(), slog.LevelWarn, "player unavailable; reconnect required", path, started, err)
				h.reconnect(w, "player-unavailable")
				return
			}
			if errors.Is(err, stateio.ErrStateRecoveryRequired) {
				h.logRequestError(r.Context(), slog.LevelError, "account state isolated for recovery", path, started, err)
				h.reconnect(w, "state-recovery")
				return
			}
			if errors.Is(err, stateio.ErrWriterFenced) {
				h.logRequestError(r.Context(), slog.LevelWarn, "stale server instance fenced", path, started, err)
				h.reconnect(w, "fenced")
				return
			}
			if errors.Is(err, ErrAccessCredentialInvalid) {
				h.logRequestError(r.Context(), slog.LevelInfo, "game access credential rejected", path, started, err)
				w.Header().Set("X-BD2-Access-Expired", "1")
				w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
				w.Header().Set("Cache-Control", "no-store")
				http.Error(w, "game access credential invalid", http.StatusUnauthorized)
				return
			}
			h.logRequestError(r.Context(), slog.LevelWarn, "session packet rejected", path, started, err)
			http.Error(w, "session packet rejected", http.StatusBadRequest)
			return
		}
		if reply.Cookie != "" {
			http.SetCookie(w, &http.Cookie{
				Name: "s", Value: reply.Cookie, Path: "/game/", HttpOnly: true,
				Secure: h.secureCookies(), SameSite: http.SameSiteLaxMode,
			})
		}
		if reply.ContentType == "" {
			reply.ContentType = "application/json; charset=utf-8"
		}
		w.Header().Set("Content-Type", reply.ContentType)
		h.logger().Info("session packet handled", "path", path, "duration_ms", elapsedMilliseconds(started), "responseBytes", len(reply.Body))
		_, _ = w.Write(reply.Body)
		return
	}
	if h.Dispatcher == nil {
		http.Error(w, "no bootstrap dispatcher", http.StatusServiceUnavailable)
		return
	}
	decoded, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(body)))
	if err != nil {
		http.Error(w, "invalid base64 request", http.StatusBadRequest)
		return
	}
	reply, err := h.Dispatcher.Dispatch(path, decoded)
	if err != nil {
		h.logger().Error("bootstrap packet failed", "path", path, "error", err)
		if errors.Is(err, ErrNotImplemented) {
			http.Error(w, "packet not implemented", http.StatusNotImplemented)
		} else {
			http.Error(w, "bad packet", http.StatusBadRequest)
		}
		return
	}
	if reply.Cookie != "" {
		http.SetCookie(w, &http.Cookie{
			Name: "s", Value: reply.Cookie, Path: "/game/", HttpOnly: true,
			Secure: h.secureCookies(), SameSite: http.SameSiteLaxMode,
		})
	}
	if path == "/ServerNowTime" && h.SessionActivity != nil {
		h.SessionActivity(r.Header.Get("Cookie"))
	}
	answer := Envelope{PacketCode: reply.PacketCode, Data: base64.StdEncoding.EncodeToString(reply.Data), ServerNowTime: h.now().UnixMilli(), Notify: reply.Notify}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	if err := json.NewEncoder(w).Encode(answer); err != nil {
		h.logger().Error("write response", "error", fmt.Errorf("%s: %w", path, err))
	}
}

func (h HTTP) reconnect(w http.ResponseWriter, reason string) {
	w.Header().Set("X-BD2-Reconnect", "1")
	w.Header().Set("X-BD2-Reconnect-Reason", reason)
	w.Header().Set("Retry-After", "1")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Connection", "close")
	http.Error(w, "server restarting", http.StatusServiceUnavailable)
}

func elapsedMilliseconds(started time.Time) float64 {
	return float64(time.Since(started).Microseconds()) / 1000
}

func (h HTTP) now() time.Time {
	if h.Now != nil {
		return h.Now()
	}
	return time.Now()
}

func (h HTTP) logger() *slog.Logger {
	if h.Logger != nil {
		return h.Logger
	}
	return slog.Default()
}

func (h HTTP) logRequestError(ctx context.Context, level slog.Level, message, path string, started time.Time, err error) {
	attrs := []slog.Attr{slog.String("path", path), slog.Float64("duration_ms", elapsedMilliseconds(started))}
	attrs = append(attrs, logging.ErrorAttributes(err)...)
	h.logger().LogAttrs(ctx, level, message, attrs...)
}

func (h HTTP) secureCookies() bool {
	return strings.EqualFold(h.Authentication.Mode, "oauth") &&
		strings.HasPrefix(strings.ToLower(h.Authentication.PublicURL), "https://")
}
