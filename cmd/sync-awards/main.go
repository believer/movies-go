// Command sync-awards adds the awards in services/awards/oscars.csv and
// baftas.csv to the movies in the database in DATABASE_URL. It doesn't read
// .env, so it only touches the database it is given. See
// docs/agents/awards.md.
package main

import (
	"believer/movies/cmd/internal/cli"
	"believer/movies/db"
	"believer/movies/services/awards"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	dryRun := flag.Bool("dry-run", false, "report what would change, and write nothing")
	flag.Parse()

	cli.Run(func(out *cli.Output) error {
		return run(out, *dryRun)
	})
}

func run(out *cli.Output, dryRun bool) error {
	sync, verb := awards.Sync, "changed"

	if dryRun {
		sync, verb = awards.Plan, "would change"
		out.Say("Dry run against %s: nothing is written", cli.Target(os.Getenv("DATABASE_URL")))
	} else {
		out.Say("Syncing %s", cli.Target(os.Getenv("DATABASE_URL")))
	}

	if err := out.Connect(); err != nil {
		return err
	}

	defer db.CloseConnection()

	// A task per ceremony, finished once its last row is checked
	var task *cli.Task

	_, err := sync(db.Client, func(r awards.Report, total int) {
		if task == nil {
			task = out.Start("%s: checking %d nominations", r.Ceremony, total)
		}

		task.Progress(r.Checked, total)

		if r.Checked == total {
			task.Done("%s", describe(r, verb))
			task = nil
		}
	})

	if err != nil {
		return err
	}

	if dryRun {
		out.Done("Rolled back: nothing was written")
	} else {
		out.Done("Committed")
	}

	return nil
}

func describe(r awards.Report, verb string) string {
	if !r.Changed() {
		return fmt.Sprintf("%s: %d nominations checked: unchanged", r.Ceremony, r.Checked)
	}

	var added, updated []cli.Item

	for _, c := range r.Changes {
		if c.Added {
			label := c.Award

			if c.Winner {
				label += " (winner)"
			}

			added = appendTo(added, c.Movie, label)
		} else {
			updated = appendTo(updated, c.Movie, c.Award+" ("+strings.Join(c.Updates, "; ")+")")
		}
	}

	return fmt.Sprintf("%s: %d nominations checked: %s %d added, %d updated", r.Ceremony, r.Checked, verb, r.Added, r.Updated) +
		cli.Section("Added", added) + cli.Section("Updated", updated)
}

// appendTo adds detail under the item for movie, which goes last if it is
// new
func appendTo(items []cli.Item, movie, detail string) []cli.Item {
	for i := range items {
		if items[i].Name == movie {
			items[i].Details = append(items[i].Details, detail)
			return items
		}
	}

	return append(items, cli.Item{Name: movie, Details: []string{detail}})
}
