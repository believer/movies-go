// Package cli gives the commands in cmd one way to show what they are doing.
// A step that takes time runs as a Task: on a terminal a spinner, with a
// progress bar where there is a count, and once it finishes a line saying
// how it went, with a green (✓) like the Makefile's. Failures go to stderr
// behind a ❌. Output that isn't a terminal gets the result lines alone, so
// it pastes cleanly into a PR.
package cli

import (
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	green  = "\033[32m"
	yellow = "\033[33m"
	cyan   = "\033[36m"
	dim    = "\033[2m"
	reset  = "\033[0m"

	// clearLine moves to the start of the line and erases it, so a task's
	// line is drawn over the one before
	clearLine = "\r\033[K"

	barWidth = 20
)

var frames = []rune("⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏")

// Output writes a command's steps and results.
type Output struct {
	stdout, stderr io.Writer
	// tty draws running tasks and timings, color colours them
	tty, color bool
	interval   time.Duration
	now        func() time.Time

	// mu guards the writes and the running task, which the spinner redraws
	mu      sync.Mutex
	running *Task
}

// New writes to stdout and stderr, drawing running tasks when stdout is a
// terminal. NO_COLOR leaves out the colours. It also sends slog's warnings
// and errors through the output, so they don't land in the middle of a
// spinner, and drops its info and debug lines.
func New() *Output {
	tty := isTerminal(os.Stdout) && os.Getenv("TERM") != "dumb"
	o := newOutput(os.Stdout, os.Stderr, tty, tty && os.Getenv("NO_COLOR") == "")

	slog.SetDefault(slog.New(o.handler()))

	return o
}

func newOutput(stdout, stderr io.Writer, tty, color bool) *Output {
	return &Output{
		stdout:   stdout,
		stderr:   stderr,
		tty:      tty,
		color:    color,
		interval: 80 * time.Millisecond,
		now:      time.Now,
	}
}

func isTerminal(f *os.File) bool {
	info, err := f.Stat()

	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Run parses the command's flags, unless it has, runs its main, and exits 1
// with its error, if any. An argument that isn't a flag exits 1 without
// running main: flag parsing stops at it and ignores the flags after it, so a
// mistyped -list would sync every list.
func Run(main func(*Output) error) {
	if !flag.Parsed() {
		flag.Parse()
	}

	os.Exit(run(New(), flag.Args(), main))
}

func run(o *Output, args []string, main func(*Output) error) int {
	if len(args) > 0 {
		quoted := make([]string, len(args))

		for i, arg := range args {
			quoted[i] = strconv.Quote(arg)
		}

		noun := "arguments"

		if len(args) == 1 {
			noun = "argument"
		}

		o.Fail(fmt.Errorf("unexpected %s %s: the command takes flags only, see -h", noun, strings.Join(quoted, " ")))
		return 1
	}

	if err := main(o); err != nil {
		o.Fail(err)
		return 1
	}

	return 0
}

// Say prints a line, such as which database a command runs against.
func (o *Output) Say(format string, args ...any) {
	o.mu.Lock()
	defer o.mu.Unlock()

	write(o.stdout, fmt.Sprintf(format, args...)+"\n")
}

// Done prints a (✓) line for a step that has no task of its own, such as a
// commit at the end of a run.
func (o *Output) Done(format string, args ...any) {
	o.mu.Lock()
	defer o.mu.Unlock()

	write(o.stdout, o.paint(green, "(✓)")+" "+fmt.Sprintf(format, args...)+"\n")
}

// Fail stops the running task, if any, and prints err on stderr.
func (o *Output) Fail(err error) {
	o.mu.Lock()
	defer o.mu.Unlock()

	if o.running != nil {
		o.running.stop()
	}

	write(o.stderr, fmt.Sprintf("❌ %s\n", err))
}

// write writes s to w. A failed write to the terminal has nowhere to be
// reported.
func write(w io.Writer, s string) {
	_, _ = io.WriteString(w, s)
}

func (o *Output) paint(color, s string) string {
	if !o.color {
		return s
	}

	return color + s + reset
}

// Task is a step that takes time. A command runs one at a time.
type Task struct {
	o       *Output
	label   string
	n       int
	total   int
	frame   int
	started time.Time
	ticker  *time.Ticker
	done    chan struct{}
}

// Start starts a task, labelled with what it is doing.
func (o *Output) Start(format string, args ...any) *Task {
	t := &Task{o: o, label: fmt.Sprintf(format, args...), started: o.now()}

	if !o.tty {
		return t
	}

	o.mu.Lock()
	defer o.mu.Unlock()

	o.running = t
	t.draw()

	t.ticker = time.NewTicker(o.interval)
	t.done = make(chan struct{})

	go t.spin()

	return t
}

func (t *Task) spin() {
	for {
		select {
		case <-t.done:
			return
		case <-t.ticker.C:
			t.o.mu.Lock()
			t.draw()
			t.o.mu.Unlock()
		}
	}
}

// Update changes what the task says it is doing.
func (t *Task) Update(format string, args ...any) {
	t.o.mu.Lock()
	defer t.o.mu.Unlock()

	t.label = fmt.Sprintf(format, args...)
}

// Progress shows that n of total things are done, drawn as a bar.
func (t *Task) Progress(n, total int) {
	t.o.mu.Lock()
	defer t.o.mu.Unlock()

	t.n, t.total = n, total
}

// Done finishes the task with a (✓) line.
func (t *Task) Done(format string, args ...any) {
	t.finish(green, "(✓)", fmt.Sprintf(format, args...))
}

// Warn finishes the task with a (!) line, for one that finished but needs
// a look.
func (t *Task) Warn(format string, args ...any) {
	t.finish(yellow, "(!)", fmt.Sprintf(format, args...))
}

func (t *Task) finish(color, icon, message string) {
	o := t.o
	o.mu.Lock()
	defer o.mu.Unlock()

	if !o.tty {
		write(o.stdout, icon+" "+message+"\n")
		return
	}

	t.stop()

	// The time goes on the first line, above any lines indented under it
	first, rest, multiline := strings.Cut(message, "\n")
	elapsed := o.now().Sub(t.started).Round(100 * time.Millisecond)
	line := o.paint(color, icon) + " " + first + " " + o.paint(dim, elapsed.String()) + "\n"

	if multiline {
		line += rest + "\n"
	}

	write(o.stdout, line)
}

// Item is one thing a command changed, with the details of how beneath it.
type Item struct {
	Name    string
	Details []string
}

// Section lists items under a title, indented beneath a task's result. It
// starts with a newline, so it's appended to the result's message, and is
// empty without items.
func Section(title string, items []Item) string {
	if len(items) == 0 {
		return ""
	}

	var b strings.Builder
	fmt.Fprintf(&b, "\n  %s:", title)

	for _, item := range items {
		fmt.Fprintf(&b, "\n    - %s", item.Name)

		for _, d := range item.Details {
			fmt.Fprintf(&b, "\n      - %s", d)
		}
	}

	return b.String()
}

// stop stops the spinner and clears its line. o.mu is held.
func (t *Task) stop() {
	if t.ticker == nil || t.o.running != t {
		return
	}

	t.ticker.Stop()
	close(t.done)
	t.o.running = nil
	write(t.o.stdout, clearLine)
}

// draw draws the task's line over the one before. o.mu is held.
func (t *Task) draw() {
	o := t.o
	var b strings.Builder

	b.WriteString(clearLine)
	b.WriteString(o.paint(cyan, "("+string(frames[t.frame%len(frames)])+")"))
	b.WriteString(" " + t.label)

	if t.total > 0 {
		filled := barWidth * min(t.n, t.total) / t.total
		fmt.Fprintf(&b, " %s%s %d/%d",
			o.paint(cyan, strings.Repeat("━", filled)),
			o.paint(dim, strings.Repeat("─", barWidth-filled)),
			t.n, t.total,
		)
	}

	t.frame++
	write(o.stdout, b.String())
}
