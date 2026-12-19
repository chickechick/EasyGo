package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/ethereum/go-ethereum/common"

	"easygo/internal/ethereum"
)

const maxBodyBytes = 1 << 20 // 1 MiB

// Handler wires HTTP endpoints to the underlying Ethereum StorageService.
type Handler struct {
	service ethereum.StorageService
	logger  *slog.Logger
}

// NewHandler creates a Handler backed by the given StorageService.
func NewHandler(service ethereum.StorageService, logger *slog.Logger) *Handler {
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		service: service,
		logger:  logger,
	}
}

// NewRouter constructs the HTTP handler with all routes and middlewares registered.
func NewRouter(service ethereum.StorageService, logger *slog.Logger) http.Handler {
	if logger == nil {
		logger = slog.Default()
	}
	h := NewHandler(service, logger)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", h.Health)
	mux.HandleFunc("POST /api/v1/kv", h.Set)
	mux.HandleFunc("GET /api/v1/kv/{key}", h.Get)
	mux.HandleFunc("DELETE /api/v1/kv/{key}", h.Delete)
	mux.HandleFunc("GET /api/v1/tx/{hash}", h.GetByTxHash)

	return withMiddleware(mux, logger)
}

type setRequest struct {
	Key   json.RawMessage `json:"key"`
	Value *string         `json:"value"`
	Wait  bool            `json:"wait"`
}

// Health handles GET /health.
func (h *Handler) Health(w http.ResponseWriter, r *http.Request) {
	status, err := h.service.Health(r.Context())
	if err != nil {
		h.logger.Error("health check failed", "error", err)
		writeError(w, http.StatusServiceUnavailable, "NODE_UNAVAILABLE", err.Error())
		return
	}
	writeOK(w, http.StatusOK, status)
}

// Set handles POST /api/v1/kv with JSON body {"key": 1 | "1", "value": "...", "wait": false}.
func (h *Handler) Set(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBodyBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_BODY", "failed to read request body")
		return
	}
	if len(body) > maxBodyBytes {
		writeError(w, http.StatusRequestEntityTooLarge, "BODY_TOO_LARGE", "request body exceeds 1 MiB limit")
		return
	}

	var req setRequest
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid JSON payload: "+err.Error())
		return
	}

	keyStr, err := parseRawKey(req.Key)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_KEY", err.Error())
		return
	}
	key, err := ethereum.ParseUint256(keyStr)
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_KEY", err.Error())
		return
	}
	if req.Value == nil {
		writeError(w, http.StatusBadRequest, "MISSING_VALUE", "value field is required")
		return
	}

	wait := req.Wait || parseBoolQuery(r, "wait")

	result, err := h.service.Set(r.Context(), key, *req.Value, wait)
	if err != nil {
		h.logger.Error("set failed", "key", key.String(), "error", err)
		writeError(w, http.StatusBadGateway, "TX_FAILED", err.Error())
		return
	}

	statusCode := http.StatusAccepted
	if result.Confirmed {
		statusCode = http.StatusOK
	}
	writeOK(w, statusCode, result)
}

// Get handles GET /api/v1/kv/{key}.
func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	key, err := ethereum.ParseUint256(r.PathValue("key"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_KEY", err.Error())
		return
	}

	kv, err := h.service.Get(r.Context(), key)
	if err != nil {
		h.logger.Error("get failed", "key", key.String(), "error", err)
		writeError(w, http.StatusBadGateway, "CONTRACT_CALL_FAILED", err.Error())
		return
	}

	writeOK(w, http.StatusOK, kv)
}

// Delete handles DELETE /api/v1/kv/{key}.
func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	key, err := ethereum.ParseUint256(r.PathValue("key"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_KEY", err.Error())
		return
	}

	wait := parseBoolQuery(r, "wait")
	result, err := h.service.Remove(r.Context(), key, wait)
	if err != nil {
		h.logger.Error("delete failed", "key", key.String(), "error", err)
		writeError(w, http.StatusBadGateway, "TX_FAILED", err.Error())
		return
	}

	statusCode := http.StatusAccepted
	if result.Confirmed {
		statusCode = http.StatusOK
	}
	writeOK(w, statusCode, result)
}

// GetByTxHash handles GET /api/v1/tx/{hash}.
func (h *Handler) GetByTxHash(w http.ResponseWriter, r *http.Request) {
	rawHash := strings.TrimSpace(r.PathValue("hash"))
	if !isValidTxHash(rawHash) {
		writeError(w, http.StatusBadRequest, "INVALID_TX_HASH", "transaction hash must be a 0x-prefixed 32-byte hex string")
		return
	}

	result, err := h.service.GetByTxHash(r.Context(), common.HexToHash(rawHash))
	if err != nil {
		switch {
		case errors.Is(err, ethereum.ErrTxNotFound):
			writeError(w, http.StatusNotFound, "TX_NOT_FOUND", err.Error())
		case errors.Is(err, ethereum.ErrContractMismatch):
			writeError(w, http.StatusBadRequest, "CONTRACT_MISMATCH", err.Error())
		case errors.Is(err, ethereum.ErrUnsupportedMethod):
			writeError(w, http.StatusBadRequest, "UNSUPPORTED_METHOD", err.Error())
		default:
			h.logger.Error("tx lookup failed", "hash", rawHash, "error", err)
			writeError(w, http.StatusBadGateway, "TX_LOOKUP_FAILED", err.Error())
		}
		return
	}

	writeOK(w, http.StatusOK, result)
}

func parseRawKey(raw json.RawMessage) (string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return "", errors.New("key field is required")
	}

	// Accept either a JSON string ("123") or a JSON integer (123).
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(trimmed, &s); err != nil {
			return "", errors.New("key must be a string or non-negative integer")
		}
		return s, nil
	}

	var num json.Number
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	if err := dec.Decode(&num); err != nil {
		return "", errors.New("key must be a string or non-negative integer")
	}
	return num.String(), nil
}

func parseBoolQuery(r *http.Request, name string) bool {
	v := strings.TrimSpace(r.URL.Query().Get(name))
	if v == "" {
		return false
	}
	b, err := strconv.ParseBool(v)
	return err == nil && b
}

func isValidTxHash(s string) bool {
	if len(s) != 66 || (!strings.HasPrefix(s, "0x") && !strings.HasPrefix(s, "0X")) {
		return false
	}
	for _, ch := range s[2:] {
		if !((ch >= '0' && ch <= '9') || (ch >= 'a' && ch <= 'f') || (ch >= 'A' && ch <= 'F')) {
			return false
		}
	}
	return true
}
