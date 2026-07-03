package logger

import (
	"bytes"
	"strings"
	"testing"
)

func TestNewJSONHandlerEmitsRecord(t *testing.T) {
	buf := &bytes.Buffer{}
	log := New(Options{Level: "debug", JSON: true, Writer: buf})
	log.Info("hello", "k", "v")
	out := buf.String()
	if !strings.Contains(out, `"msg":"hello"`) {
		t.Fatalf("expected msg field, got %q", out)
	}
	if !strings.Contains(out, `"k":"v"`) {
		t.Fatalf("expected k=v field, got %q", out)
	}
}

func TestNewRespectsLevel(t *testing.T) {
	buf := &bytes.Buffer{}
	log := New(Options{Level: "warn", JSON: true, Writer: buf})
	log.Info("should-be-filtered")
	if buf.Len() != 0 {
		t.Fatalf("info should be filtered at warn level, got %q", buf.String())
	}
	log.Warn("should-pass")
	if !strings.Contains(buf.String(), "should-pass") {
		t.Fatalf("expected warn record, got %q", buf.String())
	}
}
