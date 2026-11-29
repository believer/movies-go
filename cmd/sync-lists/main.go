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
	"log/slog"
	"net/url"
	"os"
	"strings"
)

func main() {
	slug := flag.String("list", "", "sync only the list with this slug")
	dryRun := flag.Bool("dry-run", false, "report what would change, and write nothing")
	flag.Parse()

	// Intake logs every step of adding a movie; the progress lines below
	// say enough
	slog.SetLogLoggerLevel(slog.LevelWarn)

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
	sync, verb := syncer.Sync, "adding"

	if *dryRun {
		sync, verb = syncer.Plan, "would add"
		fmt.Printf("Dry run against %s: nothing is written\n", target(os.Getenv("DATABASE_URL")))
	} else {
		fmt.Printf("Syncing %s\n", target(os.Getenv("DATABASE_URL")))
	}

	syncer.Progress = func(id string, n, total int) {
		fmt.Printf("  %s %s (%d/%d)\n", verb, id, n, total)
	}

	var reports []lists.Report

	for _, list := range all {
		fmt.Printf("%s: checking %d movies…\n", list.Slug, len(list.IDs))

		report, err := sync(list)

		if err != nil {
			db.CloseConnection()
			log.Fatal(err)
		}

		fmt.Println(describe(report))
		reports = append(reports, report)
	}

	fmt.Println(summary(reports, *dryRun))

	for _, r := range reports {
		if len(r.Unresolved) > 0 {
			db.CloseConnection()
			os.Exit(1)
		}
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

// target names the database in dsn by host and name, leaving out the
// credentials
func target(dsn string) string {
	u, err := url.Parse(dsn)

	if err != nil || u.Host == "" {
		return "the database in DATABASE_URL"
	}

	return strings.TrimPrefix(u.Path, "/") + " on " + u.Host
}

func describe(r lists.Report) string {
	if !r.Changed() && len(r.Unresolved) == 0 {
		return fmt.Sprintf("%s: unchanged (%d movies, all in the database)", r.Slug, r.Checked)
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

	if len(r.Unresolved) > 0 {
		fmt.Fprintf(&b, "\n  not on TMDB, left out (%d): %s", len(r.Unresolved), strings.Join(r.Unresolved, " "))
	}

	return b.String()
}

func summary(reports []lists.Report, dryRun bool) string {
	var unchanged, changed, unresolved int

	for _, r := range reports {
		if r.Changed() {
			changed++
		} else {
			unchanged++
		}

		if len(r.Unresolved) > 0 {
			unresolved++
		}
	}

	noun := "lists"

	if len(reports) == 1 {
		noun = "list"
	}

	parts := []string{fmt.Sprintf("%d unchanged", unchanged)}

	if changed > 0 {
		verb := "changed"

		if dryRun {
			verb = "would change"
		}

		parts = append(parts, fmt.Sprintf("%d %s", changed, verb))
	}

	if unresolved > 0 {
		parts = append(parts, fmt.Sprintf("%d with IDs not on TMDB", unresolved))
	}

	return fmt.Sprintf("%d %s checked: %s", len(reports), noun, strings.Join(parts, ", "))
}
