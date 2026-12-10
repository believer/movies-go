// Command sync-own-companies makes own_company in the database in
// DATABASE_URL match services/owncompany/own-companies.txt. With -fetch it
// instead regenerates that file from Wikidata, and touches no database. It
// doesn't read .env, so it only touches the database it is given. See
// docs/agents/own-companies.md.
package main

import (
	"believer/movies/db"
	"believer/movies/services/owncompany"
	"flag"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

const file = "services/owncompany/own-companies.txt"

func main() {
	fetch := flag.Bool("fetch", false, "regenerate "+file+" from Wikidata, run from the repo root")
	dryRun := flag.Bool("dry-run", false, "report what would change, and write nothing")
	flag.Parse()

	if *fetch {
		all, err := owncompany.Fetch(&http.Client{Timeout: time.Minute}, owncompany.WikidataEndpoint)

		if err != nil {
			log.Fatal(err)
		}

		if err := os.WriteFile(file, owncompany.Format(all), 0o644); err != nil {
			log.Fatal(err)
		}

		fmt.Printf("Wrote %d pairs to %s\n", len(all), file)
		return
	}

	all, err := owncompany.All()

	if err != nil {
		log.Fatal(err)
	}

	if err := db.InitializeConnection(); err != nil {
		log.Fatal(err)
	}

	defer db.CloseConnection()

	sync, verb := owncompany.Sync, "changed"

	if *dryRun {
		sync, verb = owncompany.Plan, "would change"
		fmt.Printf("Dry run against %s: nothing is written\n", target(os.Getenv("DATABASE_URL")))
	} else {
		fmt.Printf("Syncing %s\n", target(os.Getenv("DATABASE_URL")))
	}

	report, err := sync(db.Client, all)

	if err != nil {
		db.CloseConnection()
		log.Fatal(err)
	}

	if !report.Changed() {
		fmt.Printf("%d pairs checked: unchanged\n", report.Checked)
		return
	}

	fmt.Printf("%d pairs checked: %s %d added, %d updated, %d removed\n", report.Checked, verb, report.Added, report.Updated, report.Removed)
}

// target names the database in dsn by host and name, leaving out the
// credentials
func target(dsn string) string {
	u, err := url.Parse(dsn)

	if err != nil || u.Host == "" {
		return "the database in DATABASE_URL"
	}

	return strings.TrimPrefix(u.Path, "/") + " on " + u.Host
}
