package ai

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf8"
)

type mockStream struct {
	events []StreamEvent
	idx    int
	closed bool
}

func (m *mockStream) Next(_ context.Context) (StreamEvent, error) {
	if m.idx >= len(m.events) {
		return StreamEvent{}, io.EOF
	}
	ev := m.events[m.idx]
	m.idx++
	return ev, nil
}

func (m *mockStream) Close() error {
	m.closed = true
	return nil
}

type mockProvider struct {
	stream *mockStream
	genOut *GenOut
}

func (p *mockProvider) Generate(_ context.Context, _ *Gen) (*GenOut, error) {
	return p.genOut, nil
}

func (p *mockProvider) Stream(_ context.Context, _ *Gen) (StreamReader, error) {
	return p.stream, nil
}

func (p *mockProvider) GenerateImage(_ context.Context, _ *Img) (*ImgOut, error) {
	return nil, ErrUnsupported
}

func TestLLM2_StreamNormalEOFReturnsNilAndCloses(t *testing.T) {
	ms := &mockStream{
		events: []StreamEvent{
			{Kind: StreamKindTextDelta, Text: "你好"},
			{Kind: StreamKindTextDelta, Text: "世界"},
			{Kind: StreamKindFinish, Finish: &StreamFinish{Reason: FinishStop}},
		},
	}
	p := &mockProvider{stream: ms}
	var got strings.Builder
	if err := LLM2(context.Background(), p, "m", "sys", "hi", true, func(s string) {
		got.WriteString(s)
	}); err != nil {
		t.Fatalf("expected nil error on stream EOF, got %v", err)
	}
	if !ms.closed {
		t.Fatal("expected stream.Close() to be called")
	}
	if got.String() != "你好世界" {
		t.Fatalf("unexpected text: %q", got.String())
	}
}

func TestLLM2_StreamPropagatesStreamErrorAndAllowsNilCallback(t *testing.T) {
	wantErr := errors.New("boom")
	ms := &mockStream{
		events: []StreamEvent{
			{Kind: StreamKindTextDelta, Text: "part"},
			{Kind: StreamKindError, Err: wantErr},
		},
	}
	p := &mockProvider{stream: ms}
	err := LLM2(context.Background(), p, "m", "", "hi", true, nil)
	if !errors.Is(err, wantErr) {
		t.Fatalf("expected %v, got %v", wantErr, err)
	}
	if !ms.closed {
		t.Fatal("expected stream.Close() to be called on error")
	}
}

func TestUTF8TruncateHelpers(t *testing.T) {
	s := "你好世界🌍abc"
	if got := TruncateRunes(s, 3); got != "你好世" || !utf8.ValidString(got) {
		t.Fatalf("TruncateRunes: %q", got)
	}
	if got := TruncateTailRunes(s, 4); got != "🌍abc" || !utf8.ValidString(got) {
		t.Fatalf("TruncateTailRunes: %q", got)
	}
	if got := TruncateBytesUTF8(s, 5); got != "你" || !utf8.ValidString(got) {
		t.Fatalf("TruncateBytesUTF8: %q", got)
	}
	if got := TruncateTailBytesUTF8(s, 5); got != "abc" || !utf8.ValidString(got) {
		t.Fatalf("TruncateTailBytesUTF8: %q", got)
	}
}
