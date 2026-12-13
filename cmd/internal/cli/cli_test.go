package cli

import (
	"bytes"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// output returns an Output writing to buffers, whose clock moves a second
// on each reading and whose spinner never ticks, so what it writes is fixed
func output(tty, color bool) (*Output, *bytes.Buffer, *bytes.Buffer) {
	var stdout, stderr bytes.Buffer

	o := newOutput(&stdout, &stderr, tty, color)
	o.interval = time.Hour

	clock := time.Date(2026, 12, 12, 9, 0, 0, 0, time.UTC)
	o.now = func() time.Time {
		clock = clock.Add(time.Second)
		return clock
	}

	return o, &stdout, &stderr
}

func TestPiped(t *testing.T) {
	t.Run("prints result lines only, without colours or timings", func(t *testing.T) {
		o, stdout, stderr := output(false, false)

		o.Say("Syncing movies on localhost:5432")
		task := o.Start("Academy Awards")
		task.Progress(1, 2)
		task.Update("Academy Awards: Barbie")
		task.Done("Academy Awards: %d nominations checked", 2)
		o.Start("BAFTAs").Warn("BAFTAs: 1 left out")
		o.Done("Committed")

		assert.Equal(t, "Syncing movies on localhost:5432\n(✓) Academy Awards: 2 nominations checked\n(!) BAFTAs: 1 left out\n(✓) Committed\n", stdout.String())
		assert.Empty(t, stderr.String())
	})

	t.Run("prints a failure on stderr", func(t *testing.T) {
		o, stdout, stderr := output(false, false)

		o.Start("Academy Awards")
		o.Fail(errors.New("connection refused"))

		assert.Empty(t, stdout.String())
		assert.Equal(t, "❌ connection refused\n", stderr.String())
	})
}

func TestTerminal(t *testing.T) {
	t.Run("draws a running task, then replaces it with its result and time", func(t *testing.T) {
		o, stdout, _ := output(true, true)

		task := o.Start("Academy Awards")
		task.Progress(5, 20)
		task.draw()
		task.Done("Academy Awards: 20 nominations checked")

		assert.Equal(t,
			"\r\033[K\033[36m(⠋)\033[0m Academy Awards"+
				"\r\033[K\033[36m(⠙)\033[0m Academy Awards \033[36m━━━━━\033[0m\033[2m───────────────\033[0m 5/20"+
				"\r\033[K\033[32m(✓)\033[0m Academy Awards: 20 nominations checked \033[2m1s\033[0m\n",
			stdout.String(),
		)
	})

	t.Run("clears the running task before a failure", func(t *testing.T) {
		o, stdout, stderr := output(true, true)

		o.Start("Academy Awards")
		o.Fail(errors.New("connection refused"))

		assert.Equal(t, "\r\033[K\033[36m(⠋)\033[0m Academy Awards\r\033[K", stdout.String())
		assert.Equal(t, "❌ connection refused\n", stderr.String())
	})

	t.Run("leaves out colours with NO_COLOR", func(t *testing.T) {
		o, stdout, _ := output(true, false)

		o.Start("BAFTAs").Warn("BAFTAs: 1 left out")

		assert.Equal(t, "\r\033[K(⠋) BAFTAs\r\033[K(!) BAFTAs: 1 left out 1s\n", stdout.String())
	})
}

func TestRun(t *testing.T) {
	t.Run("exits 1 with the error", func(t *testing.T) {
		o, _, stderr := output(false, false)

		code := run(o, nil, func(*Output) error { return errors.New("DATABASE_URL isn't set") })

		assert.Equal(t, 1, code)
		assert.Equal(t, "❌ DATABASE_URL isn't set\n", stderr.String())
	})

	t.Run("exits 0 without one", func(t *testing.T) {
		o, _, stderr := output(false, false)

		assert.Equal(t, 0, run(o, nil, func(*Output) error { return nil }))
		assert.Empty(t, stderr.String())
	})

	// Flag parsing stops at the first argument that isn't a flag, so
	// sync-lists - list imdb-top-250, from -list broken across two lines,
	// would otherwise sync every list
	t.Run("exits 1 on arguments that aren't flags, without running", func(t *testing.T) {
		o, _, stderr := output(false, false)
		ran := false

		code := run(o, []string{"-", "list", "imdb-top-250"}, func(*Output) error {
			ran = true
			return nil
		})

		assert.Equal(t, 1, code)
		assert.False(t, ran)
		assert.Equal(t, "❌ unexpected arguments \"-\" \"list\" \"imdb-top-250\": the command takes flags only, see -h\n", stderr.String())
	})

	t.Run("names a single unexpected argument", func(t *testing.T) {
		o, _, stderr := output(false, false)

		assert.Equal(t, 1, run(o, []string{"oscars"}, func(*Output) error { return nil }))
		assert.Equal(t, "❌ unexpected argument \"oscars\": the command takes flags only, see -h\n", stderr.String())
	})
}

func TestLogs(t *testing.T) {
	o, stdout, stderr := output(true, false)
	logger := slog.New(o.handler()).With("type", "academy-award")

	o.Start("Academy Awards")
	logger.Info("Added award")
	logger.Warn("Could not parse award year", "year", "19x9")
	logger.Error("Failed to close connection to database")

	assert.Equal(t, "\r\033[K(⠋) Academy Awards\r\033[K\r\033[K", stdout.String(), "a log line clears the running task, which is drawn again on the next tick")
	assert.Equal(t, "(!) Could not parse award year type=academy-award year=19x9\n❌ Failed to close connection to database type=academy-award\n", stderr.String())
}

func TestTarget(t *testing.T) {
	assert.Equal(t, "movies on db.example.com:5432", Target("postgres://admin:secret@db.example.com:5432/movies?sslmode=require"))
	assert.Equal(t, "the database in DATABASE_URL", Target("host=localhost dbname=movies password=secret"))
	assert.Equal(t, "the database in DATABASE_URL", Target(""))
}

func TestWithBinaryParameters(t *testing.T) {
	for _, c := range []struct{ name, dsn, want string }{
		{"adds a query to a URL", "postgres://admin@db.example.com/movies", "postgres://admin@db.example.com/movies?binary_parameters=yes"},
		{"adds to a URL's query", "postgresql://admin@db.example.com/movies?sslmode=disable", "postgresql://admin@db.example.com/movies?sslmode=disable&binary_parameters=yes"},
		{"adds a setting to key=value pairs", "host=localhost dbname=movies", "host=localhost dbname=movies binary_parameters=yes"},
		{"keeps a URL's own setting", "postgres://db.example.com/movies?binary_parameters=no", "postgres://db.example.com/movies?binary_parameters=no"},
		{"keeps key=value pairs' own setting", "host=localhost binary_parameters=no", "host=localhost binary_parameters=no"},
		{"leaves no connection string empty", "", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			assert.Equal(t, c.want, withBinaryParameters(c.dsn))
		})
	}
}

func TestSection(t *testing.T) {
	t.Run("indents items under a title, with their details beneath", func(t *testing.T) {
		got := Section("Updated", []Item{
			{Name: "The Dark Knight", Details: []string{"Best Supporting Actor: winner no → yes"}},
			{Name: "Love Actually"},
		})

		assert.Equal(t, "\n  Updated:\n    - The Dark Knight\n      - Best Supporting Actor: winner no → yes\n    - Love Actually", got)
	})

	t.Run("is empty without items", func(t *testing.T) {
		assert.Empty(t, Section("Added", nil))
	})
}

func TestMultilineResult(t *testing.T) {
	t.Run("puts the time on the first line, above the lines indented under it", func(t *testing.T) {
		o, stdout, _ := output(true, false)

		o.Start("Academy Awards").Done("Academy Awards: 1 updated\n  Updated:\n    - Barbie")

		assert.Equal(t, "\r\033[K(⠋) Academy Awards\r\033[K(✓) Academy Awards: 1 updated 1s\n  Updated:\n    - Barbie\n", stdout.String())
	})
}
