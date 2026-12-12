package cli

import (
	"believer/movies/db"
	"net/url"
	"strings"
)

// Connect connects to the database in DATABASE_URL as a step of its own,
// since reaching a remote database can take a moment.
func (o *Output) Connect() error {
	task := o.Start("Connecting")

	if err := db.InitializeConnection(); err != nil {
		return err
	}

	task.Done("Connected")

	return nil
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
