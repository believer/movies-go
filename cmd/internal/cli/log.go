package cli

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
)

// logHandler prints slog's warnings and errors on stderr, clearing the
// running task's line first. The spinner draws it again on its next tick.
type logHandler struct {
	o     *Output
	attrs []slog.Attr
}

func (o *Output) handler() slog.Handler {
	return &logHandler{o: o}
}

func (h *logHandler) Enabled(_ context.Context, level slog.Level) bool {
	return level >= slog.LevelWarn
}

func (h *logHandler) Handle(_ context.Context, r slog.Record) error {
	var b strings.Builder

	if r.Level >= slog.LevelError {
		b.WriteString("❌ ")
	} else {
		b.WriteString(h.o.paint(yellow, "(!)") + " ")
	}

	b.WriteString(r.Message)

	attr := func(a slog.Attr) bool {
		fmt.Fprintf(&b, " %s=%v", a.Key, a.Value)
		return true
	}

	for _, a := range h.attrs {
		attr(a)
	}

	r.Attrs(attr)

	h.o.mu.Lock()
	defer h.o.mu.Unlock()

	if h.o.running != nil {
		write(h.o.stdout, clearLine)
	}

	_, err := fmt.Fprintln(h.o.stderr, b.String())

	return err
}

func (h *logHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &logHandler{o: h.o, attrs: append(h.attrs[:len(h.attrs):len(h.attrs)], attrs...)}
}

// WithGroup is ignored: the commands' logs don't group their attributes
func (h *logHandler) WithGroup(string) slog.Handler {
	return h
}
