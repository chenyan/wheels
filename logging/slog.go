package logging

import (
	"io"
	"log/slog"
)

func defaultOptions() *slog.HandlerOptions {
	return &slog.HandlerOptions{
		AddSource: true,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if a.Key == slog.SourceKey {
				s := a.Value.Any().(*slog.Source)
				s.File = Shortpath(s.File, 2)
			}
			return a
		}}
}

func GetHandler(t string, w io.Writer, opts *slog.HandlerOptions) slog.Handler {
	switch t {
	case "text":
		return slog.NewTextHandler(w, opts)
	case "json":
		return slog.NewJSONHandler(w, opts)
	default:
		return slog.NewTextHandler(w, opts)
	}
}

// NewSFDailyTextLogger 天切片文本日志
func NewSFDailyTextLogger(path string, level slog.Level) (*slog.Logger, io.Closer, error) {
	return NewSFLogger(path, level, WhenDaily, "text")
}

// NewSFDailyJSONLogger 天切片结构化日志
func NewSFDailyJSONLogger(path string, level slog.Level) (*slog.Logger, io.Closer, error) {
	return NewSFLogger(path, level, WhenDaily, "json")
}

// NewSFHourlyTextLogger 小时切片文本日志
func NewSFHourlyTextLogger(path string, level slog.Level) (*slog.Logger, io.Closer, error) {
	return NewSFLogger(path, level, WhenHourly, "text")
}

// NewSFHourlyJSONLogger 小时切片结构化日志
func NewSFHourlyJSONLogger(path string, level slog.Level) (*slog.Logger, io.Closer, error) {
	return NewSFLogger(path, level, WhenHourly, "json")
}

func NewSFLogger(path string, level slog.Level, when int, handlerType string) (*slog.Logger, io.Closer, error) {
	trf, err := NewTimedRotatingFile(path, when, FileNameFormats[when])
	if err != nil {
		return nil, nil, err
	}
	opts := defaultOptions()
	opts.Level = level
	return slog.New(GetHandler(handlerType, trf, opts)), trf, nil
}
