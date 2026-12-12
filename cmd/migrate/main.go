// Command migrate applies pending migrations to the database in DATABASE_URL.
// It doesn't read .env, so it only touches the database it is given. make
// schema runs it against a scratch database.
package main

import (
	"believer/movies/cmd/internal/cli"
	"believer/movies/db"
	"context"
	"os"
	"strings"
)

func main() {
	cli.Run(run)
}

func run(out *cli.Output) error {
	out.Say("Migrating %s", cli.Target(os.Getenv("DATABASE_URL")))

	if err := out.Connect(); err != nil {
		return err
	}

	defer db.CloseConnection()

	task := out.Start("Applying pending migrations")
	applied, err := db.Migrate(context.Background(), db.Client.DB)

	if err != nil {
		return err
	}

	if len(applied) == 0 {
		task.Done("Up to date: no migrations to apply")
		return nil
	}

	task.Done("Applied %s", strings.Join(applied, ", "))

	return nil
}
