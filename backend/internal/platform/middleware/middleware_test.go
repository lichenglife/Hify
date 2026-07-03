package middleware

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"

	"github.com/lichenglife/Hify/backend/internal/platform/httpx"
)

func init() { gin.SetMode(gin.TestMode) }

func TestRequestIDIsGeneratedAndExposed(t *testing.T) {
	engine := gin.New()
	engine.Use(RequestID())
	engine.GET("/x", func(c *gin.Context) {
		if id := httpx.RequestIDFromContext(c.Request.Context()); id == "" {
			t.Fatalf("request id not set on context")
		}
		c.Status(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	engine.ServeHTTP(rec, req)
	if got := rec.Header().Get("X-Request-ID"); got == "" {
		t.Fatalf("response missing X-Request-ID")
	}
}

func TestRequestIDPassThrough(t *testing.T) {
	want := "client-supplied-id"
	engine := gin.New()
	engine.Use(RequestID())
	engine.GET("/x", func(c *gin.Context) {
		if got := httpx.RequestIDFromContext(c.Request.Context()); got != want {
			t.Fatalf("ctx id = %q", got)
		}
		c.Status(http.StatusOK)
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("X-Request-ID", want)
	engine.ServeHTTP(rec, req)
}

func TestRecoverWritesInternalErrorAndLeaksNoStack(t *testing.T) {
	buf := &bytes.Buffer{}
	logger := slog.New(slog.NewTextHandler(buf, nil))
	engine := gin.New()
	engine.Use(Recover(logger))
	engine.GET("/x", func(_ *gin.Context) { panic("boom") })
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	engine.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Body)
	if !strings.Contains(string(body), `"code":"internal_error"`) {
		t.Fatalf("body missing internal_error: %s", body)
	}
	if strings.Contains(string(body), "goroutine") || strings.Contains(string(body), "boom") {
		t.Fatalf("body leaked stack/panic message: %s", body)
	}
	if !strings.Contains(buf.String(), "panic recovered") {
		t.Fatalf("expected panic log, got %q", buf.String())
	}
}