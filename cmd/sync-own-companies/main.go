// Command sync-own-companies makes own_company in the database in
// DATABASE_URL match services/owncompany/own-companies.txt. With -fetch it
// instead regenerates that file from Wikidata, and touches no database. It
// doesn't read .env, so it only touches the database it is given. See
// docs/agents/own-companies.md.
package main

import (
	"believer/movies/cmd/internal/cli"
	"believer/movies/db"
	"believer/movies/services/owncompany"
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"
)

const file = "services/owncompany/own-companies.txt"

func main() {
	fetch := flag.Bool("fetch", false, "regenerate "+file+" from Wikidata, run from the repo root")
	dryRun := flag.Bool("dry-run", false, "report what would change, and write nothing")
	flag.Parse()

	cli.Run(func(out *cli.Output) error {
		if *fetch {
			return fetchFile(out)
		}

		return sync(out, *dryRun)
	})
}

func fetchFile(out *cli.Output) error {
	task := out.Start("Fetching pairs from Wikidata")
	all, err := owncompany.Fetch(&http.Client{Timeout: time.Minute}, owncompany.WikidataEndpoint)

	if err != nil {
		return err
	}

	if err := os.WriteFile(file, owncompany.Format(all), 0o644); err != nil {
		return err
	}

	task.Done("Wrote %d pairs to %s", len(all), file)

	return nil
}

func sync(out *cli.Output, dryRun bool) error {
	all, err := owncompany.All()

	if err != nil {
		return err
	}

	sync, verb := owncompany.Sync, "changed"

	if dryRun {
		sync, verb = owncompany.Plan, "would change"
		out.Say("Dry run against %s: nothing is written", cli.Target(os.Getenv("DATABASE_URL")))
	} else {
		out.Say("Syncing %s", cli.Target(os.Getenv("DATABASE_URL")))
	}

	if err := out.Connect(); err != nil {
		return err
	}

	defer db.CloseConnection()

	task := out.Start("Checking %d pairs", len(all))
	report, err := sync(db.Client, all)

	if err != nil {
		return err
	}

	task.Done("%s", describe(report, verb))

	return nil
}

func describe(r owncompany.Report, verb string) string {
	if !r.Changed() {
		return fmt.Sprintf("%d pairs checked: unchanged", r.Checked)
	}

	var added, updated, removed []cli.Item

	for _, c := range r.Changes {
		name := c.Person + ", " + c.Company

		switch c.Kind {
		case owncompany.Added:
			added = append(added, cli.Item{Name: name + " (" + c.Now + ")"})
		case owncompany.Updated:
			updated = append(updated, cli.Item{Name: name, Details: []string{c.Was + " → " + c.Now}})
		case owncompany.Removed:
			removed = append(removed, cli.Item{Name: name + " (" + c.Was + ")"})
		}
	}

	return fmt.Sprintf("%d pairs checked: %s %d added, %d updated, %d removed", r.Checked, verb, r.Added, r.Updated, r.Removed) +
		cli.Section("Added", added) + cli.Section("Updated", updated) + cli.Section("Removed", removed)
}
