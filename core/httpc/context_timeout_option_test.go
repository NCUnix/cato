package httpc

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestContextTimeoutOptionPassesThroughBeforeDeadline(t *testing.T) {
	opt := &ContextTimeoutOption{Timeout: 200 * time.Millisecond}
	var hasDeadline bool
	handler := opt.Next(func(w http.ResponseWriter, r *http.Request) {
		_, hasDeadline = r.Context().Deadline()
		w.Header().Set("X-Test", "ok")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte("done"))
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if !hasDeadline {
		t.Fatal("expected request context to have a deadline")
	}
	if recorder.Code != http.StatusCreated {
		t.Fatalf("unexpected status: got %d want %d", recorder.Code, http.StatusCreated)
	}
	if recorder.Header().Get("X-Test") != "ok" {
		t.Fatalf("unexpected header: got %q want %q", recorder.Header().Get("X-Test"), "ok")
	}
	if recorder.Body.String() != "done" {
		t.Fatalf("unexpected body: got %q want %q", recorder.Body.String(), "done")
	}
}

func TestContextTimeoutOptionCancelsHandlerOnTimeout(t *testing.T) {
	opt := &ContextTimeoutOption{Timeout: 20 * time.Millisecond}
	var ctxErr error
	handler := opt.Next(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			ctxErr = r.Context().Err()
			w.WriteHeader(http.StatusRequestTimeout)
		case <-time.After(time.Second):
			w.WriteHeader(http.StatusInternalServerError)
		}
	})

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/", nil))

	if !errors.Is(ctxErr, context.DeadlineExceeded) {
		t.Fatalf("unexpected context error: got %v want %v", ctxErr, context.DeadlineExceeded)
	}
	if recorder.Code != http.StatusRequestTimeout {
		t.Fatalf("unexpected status: got %d want %d", recorder.Code, http.StatusRequestTimeout)
	}
}

func TestContextTimeoutOptionCancelsContextAfterHandlerReturns(t *testing.T) {
	opt := &ContextTimeoutOption{Timeout: time.Second}
	var requestCtx context.Context
	handler := opt.Next(func(w http.ResponseWriter, r *http.Request) {
		requestCtx = r.Context()
	})

	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/", nil))

	if !errors.Is(requestCtx.Err(), context.Canceled) {
		t.Fatalf("unexpected context error after handler return: got %v want %v", requestCtx.Err(), context.Canceled)
	}
}

func TestContextTimeoutOptionRespectsEarlierParentDeadline(t *testing.T) {
	opt := &ContextTimeoutOption{Timeout: time.Second}
	parent, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()

	var ctxErr error
	handler := opt.Next(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			ctxErr = r.Context().Err()
		case <-time.After(time.Second):
		}
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(parent)
	handler.ServeHTTP(httptest.NewRecorder(), req)

	if !errors.Is(ctxErr, context.DeadlineExceeded) {
		t.Fatalf("unexpected context error: got %v want %v", ctxErr, context.DeadlineExceeded)
	}
}

func TestContextTimeoutOptionDisabled(t *testing.T) {
	parent := context.Background()
	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(parent)

	for name, opt := range map[string]*ContextTimeoutOption{
		"nil":      nil,
		"zero":     {},
		"negative": {Timeout: -time.Second},
	} {
		t.Run(name, func(t *testing.T) {
			var gotCtx context.Context
			handler := opt.Next(func(w http.ResponseWriter, r *http.Request) {
				gotCtx = r.Context()
				w.WriteHeader(http.StatusNoContent)
			})

			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)

			if gotCtx != parent {
				t.Fatal("expected option to leave request context unchanged")
			}
			if recorder.Code != http.StatusNoContent {
				t.Fatalf("unexpected status: got %d want %d", recorder.Code, http.StatusNoContent)
			}
		})
	}
}
