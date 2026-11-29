// Command sync-lists makes the official lists in the database in
// DATABASE_URL match their files in services/lists, adding missing movies
// from TMDB with TMDB_API_KEY. It doesn't read .env, so it only touches the
// database it is given. See docs/agents/official-lists.md.
package main

import (
	"believer/movies/db"
	"believer/movies/services/intake"
	"believer/movies/services/lists"
	"believer/movies/services/tmdb"
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
)

func main() {
	slug := flag.String("list", "", "sync only the list with this slug")
	dryRun := flag.Bool("dry-run", false, "report what would change, and write nothing")
	flag.Parse()

	all, err := lists.All()

	if err != nil {
		log.Fatal(err)
	}

	if *slug != "" {
		all = only(all, *slug)
	}

	if len(all) == 0 {
		log.Fatalf("no list with the slug %q", *slug)
	}

	if err := db.InitializeConnection(); err != nil {
		log.Fatal(err)
	}

	defer db.CloseConnection()

	source := tmdb.Client{}
	syncer := lists.New(db.Client, intake.New(db.Client, source), source)
	unresolved := false

	for _, list := range all {
		sync := syncer.Sync

		if *dryRun {
			sync = syncer.Plan
		}

		report, err := sync(list)

		if err != nil {
			db.CloseConnection()
			log.Fatal(err)
		}

		fmt.Println(describe(report))
		unresolved = unresolved || len(report.Unresolved) > 0
	}

	if unresolved {
		db.CloseConnection()
		os.Exit(1)
	}
}

func only(all []lists.List, slug string) []lists.List {
	for _, list := range all {
		if list.Slug == slug {
			return []lists.List{list}
		}
	}

	return nil
}

func describe(r lists.Report) string {
	if !r.Changed() && len(r.Unresolved) == 0 {
		return r.Slug + ": unchanged"
	}

	var changes []string

	if r.Created {
		changes = append(changes, "new list")
	}

	if r.Updated {
		changes = append(changes, "name, description or source changed")
	}

	changes = append(changes, fmt.Sprintf("%d movies added, %d removed, %d reranked", r.Added, r.Removed, r.Reranked))

	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s", r.Slug, strings.Join(changes, "; "))

	if len(r.NewMovies) > 0 {
		fmt.Fprintf(&b, "\n  new in the database (%d): %s", len(r.NewMovies), strings.Join(r.NewMovies, " "))
	}

	if len(r.Unresolved) > 0 {
		fmt.Fprintf(&b, "\n  not on TMDB, left out (%d): %s", len(r.Unresolved), strings.Join(r.Unresolved, " "))
	}

	return b.String()
}
