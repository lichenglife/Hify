package httpx

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
)

func init() { gin.SetMode(gin.TestMode) }

func TestWriteErrorEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	req := httptest.NewRequest(http.MethodGet, "/x", nil).
		WithContext(WithRequestID(context.Background(), "req-123"))
	c.Request = req

	WriteError(c, http.StatusBadRequest, "validation_failed", "name required")

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d", w.Code)
	}
	var got ErrorResponse
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v body=%s", err, w.Body.String())
	}
	if got.Error.Code != "validation_failed" {
		t.Fatalf("code = %q", got.Error.Code)
	}
	if got.Error.RequestID != "req-123" {
		t.Fatalf("request_id = %q", got.Error.RequestID)
	}
}