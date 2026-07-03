package rag

import (
	"strings"
	"testing"
)

func TestSplit_Empty(t *testing.T) {
	if got := Split("", 800, 100); got != nil {
		t.Fatalf("expected nil for empty, got %v", got)
	}
}

func TestSplit_ShortTextSingleChunk(t *testing.T) {
	text := "这是一段短文本。"
	got := Split(text, 800, 100)
	if len(got) != 1 || got[0] != text {
		t.Fatalf("expected single chunk equal to text, got %v", got)
	}
}

func TestSplit_FixedSizeWithOverlap(t *testing.T) {
	// 20 rune,chunkSize=5,overlap=2 → step=3。
	// 块:[0:5],[3:8],[6:11],[9:14],[12:17],[15:20]
	text := "0123456789abcdefghij" // 20 rune
	got := Split(text, 5, 2)
	want := []string{"01234", "34567", "6789a", "9abcd", "cdefg", "fghij"}
	if len(got) != len(want) {
		t.Fatalf("expected %d chunks, got %d: %v", len(want), len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("chunk %d: want %q got %q", i, want[i], got[i])
		}
	}
}

func TestSplit_OverlapCoversBoundary(t *testing.T) {
	// 验证相邻块有 overlap 重叠:块 i 的末尾 overlap rune == 块 i+1 的开头 overlap rune。
	text := strings.Repeat("x", 30)
	got := Split(text, 10, 3) // step=7
	for i := 0; i+1 < len(got); i++ {
		tail := got[i][len(got[i])-3:]
		head := got[i+1][:3]
		if tail != head {
			t.Errorf("overlap broken between chunk %d and %d: tail=%q head=%q", i, i+1, tail, head)
		}
	}
}

func TestSplit_DefaultsForBadParams(t *testing.T) {
	// chunkSize<=0 → 用默认;overlap>=chunkSize → 降级。
	text := strings.Repeat("a", 2000)
	got := Split(text, 0, 100000)
	if len(got) < 2 {
		t.Fatalf("expected multiple chunks with default params, got %d", len(got))
	}
	// 每块不超过 defaultChunkSize(800)。
	for i, c := range got {
		if len([]rune(c)) > 800 {
			t.Errorf("chunk %d exceeds 800 rune: %d", i, len([]rune(c)))
		}
	}
}

func TestSplit_RuneAware(t *testing.T) {
	// 中文每字一个 rune,验证按 rune 而非 byte 切。
	text := strings.Repeat("中", 10) // 10 rune, 30 byte
	got := Split(text, 4, 1)          // step=3 → [0:4],[3:7],[6:10]
	want := []string{"中中中中", "中中中中", "中中中中"}
	if len(got) != 3 {
		t.Fatalf("expected 3 chunks, got %d: %v", len(got), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("chunk %d: want %q got %q", i, want[i], got[i])
		}
	}
}
