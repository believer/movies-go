// Command sync-lists makes the official lists in the database in
// DATABASE_URL match their files in services/lists, adding missing movies
// from TMDB with TMDB_API_KEY. It doesn't read .env, so it only touches the
// database it is given. See docs/agents/official-lists.md.
package main

import (
	"believer/movies/cmd/internal/cli"
	"believer/movies/db"
	"believer/movies/services/intake"
	"believer/movies/services/lists"
	"believer/movies/services/tmdb"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
)

func main() {
	slug := flag.String("list", "", "sync only the list with this slug")
	dryRun := flag.Bool("dry-run", false, "report what would change, and write nothing")
	flag.Parse()

	cli.Run(func(out *cli.Output) error {
		return run(out, *slug, *dryRun)
	})
}

func run(out *cli.Output, slug string, dryRun bool) error {
	all, err := lists.All()

	if err != nil {
		return err
	}

	if slug != "" {
		all = only(all, slug)
	}

	if len(all) == 0 {
		return fmt.Errorf("no list with the slug %q", slug)
	}

	if dryRun {
		out.Say("Dry run against %s: nothing is written", cli.Target(os.Getenv("DATABASE_URL")))
	} else {
		out.Say("Syncing %s", cli.Target(os.Getenv("DATABASE_URL")))
	}

	if err := out.Connect(); err != nil {
		return err
	}

	defer db.CloseConnection()

	source := tmdb.Client{}
	syncer := lists.New(db.Client, intake.New(db.Client, source), source)
	sync, verb := syncer.Sync, "adding"

	if dryRun {
		sync, verb = syncer.Plan, "would add"
	}

	var reports []lists.Report

	for _, list := range all {
		task := out.Start("%s: checking %d movies", list.Slug, len(list.IDs))

		syncer.Progress = func(id string, n, total int) {
			task.Update("%s: %s %s", list.Slug, verb, id)
			task.Progress(n-1, total)
		}

		report, err := sync(list)

		if err != nil {
			return err
		}

		if len(report.Unresolved) > 0 {
			task.Warn("%s", describe(report))
		} else {
			task.Done("%s", describe(report))
		}

		reports = append(reports, report)
	}

	for _, r := range reports {
		if len(r.Unresolved) > 0 {
			return errors.New(summary(reports, dryRun))
		}
	}

	out.Done("%s", summary(reports, dryRun))

	return nil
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

	var edits []cli.Item

	for _, e := range r.Edits {
		edits = append(edits, cli.Item{Name: e})
	}

	b.WriteString(cli.Section("List changed", edits))
	b.WriteString(cli.Section("Added", items(r.AddedMovies, func(p lists.Placed) string { return rank(p.Now) })))
	b.WriteString(cli.Section("Removed", items(r.RemovedMovies, func(p lists.Placed) string { return rank(p.Was) })))
	b.WriteString(cli.Section("Reranked", items(r.RerankedMovies, func(p lists.Placed) string {
		return fmt.Sprintf(": %s → %s", orUnranked(p.Was), orUnranked(p.Now))
	})))

	if len(r.Unresolved) > 0 {
		fmt.Fprintf(&b, "\n  not on TMDB, left out (%d): %s", len(r.Unresolved), strings.Join(r.Unresolved, " "))
	}

	return b.String()
}

func items(movies []lists.Placed, suffix func(lists.Placed) string) []cli.Item {
	var out []cli.Item

	for _, m := range movies {
		out = append(out, cli.Item{Name: m.Name + suffix(m)})
	}

	return out
}

// rank is how a movie's rank is shown beside its title, if it has one
func rank(n int) string {
	if n == 0 {
		return ""
	}

	return fmt.Sprintf(" (#%d)", n)
}

func orUnranked(n int) string {
	if n == 0 {
		return "unranked"
	}

	return fmt.Sprintf("#%d", n)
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
