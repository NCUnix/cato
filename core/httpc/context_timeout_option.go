package httpc

import (
	"context"
	"net/http"
	"time"
)

// ContextTimeoutOption is a lightweight timeout option that only derives the
// request context with context.WithTimeout.
//
// Unlike TimeoutOption, it does not run the handler in a separate goroutine and
// does not buffer or replace the response writer. The handler and downstream
// calls must respect the request context for the timeout to take effect.
type ContextTimeoutOption struct {
	Timeout time.Duration
}

func (t *ContextTimeoutOption) Next(f http.HandlerFunc) http.HandlerFunc {
	if t == nil || t.Timeout <= 0 {
		return f
	}
	timeout := t.Timeout
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), timeout)
		defer cancel()
		f(w, r.WithContext(ctx))
	}
}

var _ HttpOption = (*ContextTimeoutOption)(nil)
