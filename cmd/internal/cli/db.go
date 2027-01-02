package cli

import (
	"believer/movies/db"
	"net/url"
	"os"
	"strings"
)

// ConnectSync logs the target database and connects to it.
func (o *Output) ConnectSync(dryRun bool) error {
	target := Target(os.Getenv("DATABASE_URL"))
	if dryRun {
		o.Say("Dry run against %s: nothing is written", target)
	} else {
		o.Say("Syncing %s", target)
	}

	return o.Connect()
}

// Connect connects to the database in DATABASE_URL as a step of its own,
// since reaching a remote database can take a moment. It connects with
// withBinaryParameters.
func (o *Output) Connect() error {
	task := o.Start("Connecting")

	if err := db.Connect(withBinaryParameters(os.Getenv("DATABASE_URL"))); err != nil {
		return err
	}

	task.Done("Connected")

	return nil
}

// withBinaryParameters turns on lib/pq's binary_parameters in dsn, unless dsn
// sets it. lib/pq then sends a query with arguments in one round trip rather
// than two, which halves the time a sync's many small queries spend on a
// distant database.
func withBinaryParameters(dsn string) string {
	if dsn == "" || strings.Contains(dsn, "binary_parameters") {
		return dsn
	}

	if !strings.HasPrefix(dsn, "postgres://") && !strings.HasPrefix(dsn, "postgresql://") {
		return dsn + " binary_parameters=yes"
	}

	if strings.Contains(dsn, "?") {
		return dsn + "&binary_parameters=yes"
	}

	return dsn + "?binary_parameters=yes"
}

// Target names the database in dsn by host and name, leaving out the
// credentials
func Target(dsn string) string {
	u, err := url.Parse(dsn)

	if err != nil || u.Host == "" {
		return "the database in DATABASE_URL"
	}

	return strings.TrimPrefix(u.Path, "/") + " on " + u.Host
}
