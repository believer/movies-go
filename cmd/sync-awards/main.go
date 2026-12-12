// Command sync-awards adds the awards in services/awards/oscars.csv and
// baftas.csv to the movies in the database in DATABASE_URL. It doesn't read
// .env, so it only touches the database it is given. See
// docs/agents/awards.md.
package main

import (
	"believer/movies/db"
	"believer/movies/services/awards"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"strings"
)

func main() {
	dryRun := flag.Bool("dry-run", false, "report what would change, and write nothing")
	flag.Parse()

	if err := db.InitializeConnection(); err != nil {
		log.Fatal(err)
	}

	defer db.CloseConnection()

	sync, verb := awards.Sync, "changed"

	if *dryRun {
		sync, verb = awards.Plan, "would change"
		fmt.Printf("Dry run against %s: nothing is written\n", target(os.Getenv("DATABASE_URL")))
	} else {
		fmt.Printf("Syncing %s\n", target(os.Getenv("DATABASE_URL")))
	}

	reports, err := sync(db.Client)

	if err != nil {
		db.CloseConnection()
		log.Fatal(err)
	}

	for _, r := range reports {
		if !r.Changed() {
			fmt.Printf("%s: %d nominations checked: unchanged\n", r.Ceremony, r.Checked)
			continue
		}

		fmt.Printf("%s: %d nominations checked: %s %d added, %d updated\n", r.Ceremony, r.Checked, verb, r.Added, r.Updated)
	}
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
