package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ethereum/go-ethereum/common"

	"easygo/internal/ethereum"
)

type mockStorageService struct {
	setFn         func(ctx context.Context, key *big.Int, value string, wait bool) (*ethereum.TxResult, error)
	getFn         func(ctx context.Context, key *big.Int) (*ethereum.KeyValue, error)
	removeFn      func(ctx context.Context, key *big.Int, wait bool) (*ethereum.TxResult, error)
	getByTxHashFn func(ctx context.Context, txHash common.Hash) (*ethereum.TxLookupResult, error)
	healthFn      func(ctx context.Context) (*ethereum.HealthStatus, error)
}

func (m *mockStorageService) Set(ctx context.Context, key *big.Int, value string, wait bool) (*ethereum.TxResult, error) {
	return m.setFn(ctx, key, value, wait)
}
func (m *mockStorageService) Get(ctx context.Context, key *big.Int) (*ethereum.KeyValue, error) {
	return m.getFn(ctx, key)
}
func (m *mockStorageService) Remove(ctx context.Context, key *big.Int, wait bool) (*ethereum.TxResult, error) {
	return m.removeFn(ctx, key, wait)
}
func (m *mockStorageService) GetByTxHash(ctx context.Context, txHash common.Hash) (*ethereum.TxLookupResult, error) {
	return m.getByTxHashFn(ctx, txHash)
}
func (m *mockStorageService) Health(ctx context.Context) (*ethereum.HealthStatus, error) {
	return m.healthFn(ctx)
}
func (m *mockStorageService) Close() {}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestHealthEndpoint(t *testing.T) {
	svc := &mockStorageService{
		healthFn: func(ctx context.Context) (*ethereum.HealthStatus, error) {
			return &ethereum.HealthStatus{
				Status:          "ok",
				ChainID:         "1337",
				BlockNumber:     12,
				ContractAddress: "0x5FbDB2315678afecb367f032d93F642f64180aa3",
				Account:         "0xf39Fd6e51aad88F6F4ce6aB8827279cffFb92266",
			}, nil
		},
	}

	router := NewRouter(svc, discardLogger())
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	var env Envelope
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if !env.OK {
		t.Errorf("expected ok=true, got %+v", env)
	}
}

func TestSetEndpoint(t *testing.T) {
	var capturedKey, capturedVal string
	var capturedWait bool

	svc := &mockStorageService{
		setFn: func(ctx context.Context, key *big.Int, value string, wait bool) (*ethereum.TxResult, error) {
			capturedKey = key.String()
			capturedVal = value
			capturedWait = wait
			return &ethereum.TxResult{
				TxHash:      "0xaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
				Key:         key.String(),
				Value:       value,
				Confirmed:   wait,
				BlockNumber: 5,
				Status:      "confirmed",
			}, nil
		},
	}

	router := NewRouter(svc, discardLogger())

	t.Run("accepts integer key and wait=true", func(t *testing.T) {
		body := bytes.NewBufferString(`{"key": 42, "value": "HelloWorld", "wait": true}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/kv", body)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
		}
		if capturedKey != "42" || capturedVal != "HelloWorld" || !capturedWait {
			t.Errorf("unexpected args: key=%q val=%q wait=%v", capturedKey, capturedVal, capturedWait)
		}
	})

	t.Run("accepts string uint256 key and returns 202 when wait=false", func(t *testing.T) {
		bigKey := "115792089237316195423570985008687907853269984665640564039457584007913129639935"
		body := bytes.NewBufferString(`{"key": "` + bigKey + `", "value": "max"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/kv", body)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusAccepted {
			t.Fatalf("status = %d, want 202; body=%s", rec.Code, rec.Body.String())
		}
		if capturedKey != bigKey {
			t.Errorf("key = %q, want %q", capturedKey, bigKey)
		}
	})

	t.Run("rejects missing value", func(t *testing.T) {
		body := bytes.NewBufferString(`{"key": 1}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/kv", body)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("rejects negative key", func(t *testing.T) {
		body := bytes.NewBufferString(`{"key": -1, "value": "bad"}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/kv", body)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})
}

func TestGetAndDeleteEndpoints(t *testing.T) {
	svc := &mockStorageService{
		getFn: func(ctx context.Context, key *big.Int) (*ethereum.KeyValue, error) {
			return &ethereum.KeyValue{
				Key:    key.String(),
				Value:  "stored",
				Exists: true,
			}, nil
		},
		removeFn: func(ctx context.Context, key *big.Int, wait bool) (*ethereum.TxResult, error) {
			return &ethereum.TxResult{
				TxHash:    "0xbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
				Key:       key.String(),
				Confirmed: wait,
				Status:    "pending",
			}, nil
		},
	}

	router := NewRouter(svc, discardLogger())

	req := httptest.NewRequest(http.MethodGet, "/api/v1/kv/7", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET status = %d, want 200", rec.Code)
	}

	badReq := httptest.NewRequest(http.MethodGet, "/api/v1/kv/not-a-number", nil)
	badRec := httptest.NewRecorder()
	router.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("GET invalid key status = %d, want 400", badRec.Code)
	}

	delReq := httptest.NewRequest(http.MethodDelete, "/api/v1/kv/7?wait=true", nil)
	delRec := httptest.NewRecorder()
	router.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE status = %d, want 200", delRec.Code)
	}
}

func TestGetByTxHashEndpoint(t *testing.T) {
	validHash := "0x1111111111111111111111111111111111111111111111111111111111111111"

	t.Run("valid hash returns 200", func(t *testing.T) {
		svc := &mockStorageService{
			getByTxHashFn: func(ctx context.Context, txHash common.Hash) (*ethereum.TxLookupResult, error) {
				return &ethereum.TxLookupResult{
					TxHash:       txHash.Hex(),
					Method:       "set",
					Status:       "confirmed",
					BlockNumber:  10,
					Key:          "1",
					TxValue:      "v1",
					CurrentValue: "v2",
					Exists:       true,
				}, nil
			},
		}
		router := NewRouter(svc, discardLogger())
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tx/"+validHash, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
	})

	t.Run("invalid hash returns 400", func(t *testing.T) {
		router := NewRouter(&mockStorageService{}, discardLogger())
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tx/0x1234", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("not found returns 404", func(t *testing.T) {
		svc := &mockStorageService{
			getByTxHashFn: func(ctx context.Context, txHash common.Hash) (*ethereum.TxLookupResult, error) {
				return nil, ethereum.ErrTxNotFound
			},
		}
		router := NewRouter(svc, discardLogger())
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tx/"+validHash, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
	})

	t.Run("contract mismatch returns 400", func(t *testing.T) {
		svc := &mockStorageService{
			getByTxHashFn: func(ctx context.Context, txHash common.Hash) (*ethereum.TxLookupResult, error) {
				return nil, ethereum.ErrContractMismatch
			},
		}
		router := NewRouter(svc, discardLogger())
		req := httptest.NewRequest(http.MethodGet, "/api/v1/tx/"+validHash, nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d, want 400", rec.Code)
		}
	})

	t.Run("panic recovery returns 500 JSON", func(t *testing.T) {
		svc := &mockStorageService{
			healthFn: func(ctx context.Context) (*ethereum.HealthStatus, error) {
				panic(errors.New("boom"))
			},
		}
		router := NewRouter(svc, discardLogger())
		req := httptest.NewRequest(http.MethodGet, "/health", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("status = %d, want 500", rec.Code)
		}
	})
}
