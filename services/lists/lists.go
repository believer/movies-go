// Package lists holds the official lists, one file per list, and syncs them
// into the database. See Official list in GLOSSARY.md and
// docs/agents/official-lists.md.
package lists

import (
	"bufio"
	"bytes"
	"embed"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// files holds a .txt file per official list, so the binary needs no files
// beside it to sync them.
//
//go:embed *.txt
var files embed.FS

// List is an official list as its file describes it.
type List struct {
	// Slug comes from the file's name, and identifies the list in the
	// database and in its URL
	Slug        string
	Name        string
	Description string
	Source      string
	// Unranked lists, like a checklist, give their movies no rank
	Unranked bool
	// IDs are IMDb (tt…) or TMDB IDs, in the file's order
	IDs []string
	// Ranks holds each ID's rank: its place in the file, counting - lines,
	// or for a tie the rank of the line above. Without Ranks, each ID ranks
	// by its place.
	Ranks []int
}

// Rank returns the rank of the ith ID, or 0 on an unranked list.
func (l List) Rank(i int) int {
	if l.Unranked {
		return 0
	}

	if l.Ranks == nil {
		return i + 1
	}

	return l.Ranks[i]
}

var validID = regexp.MustCompile(`^(tt[0-9]+|[0-9]+)$`)

// Parse reads a list file. It starts with "key: value" lines for name,
// description (optional), source and ranked (optional, yes or no), then a
// blank line, then one ID per line. A line starting with = ties with the line above, so a tie at 21 is
// followed by 23. A - in place of an ID keeps a place in the ranking for a
// movie that can't be added, such as a TV series. A # starts a comment, such
// as the movie's title after its ID.
func Parse(slug string, data []byte) (List, error) {
	list := List{Slug: slug}
	var ranked string
	header := map[string]*string{"name": &list.Name, "description": &list.Description, "source": &list.Source, "ranked": &ranked}
	seenKeys := map[string]bool{}
	seenIDs := map[string]bool{}
	inHeader := true
	// places counts the lines with a movie or a -, and rank is the last
	// line's rank
	places, rank := 0, 0

	scanner := bufio.NewScanner(bytes.NewReader(data))

	for n := 1; scanner.Scan(); n++ {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		line = strings.TrimSpace(line)

		if inHeader {
			// The first blank line after the keys ends the header
			if strings.TrimSpace(scanner.Text()) == "" {
				inHeader = len(seenKeys) == 0
				continue
			}

			if line == "" {
				continue
			}

			key, value, ok := strings.Cut(line, ":")
			field, known := header[key]

			if !ok || !known {
				return List{}, fmt.Errorf("%s:%d: expected name, description, source or ranked, got %q", slug, n, line)
			}

			if seenKeys[key] {
				return List{}, fmt.Errorf("%s:%d: %s given twice", slug, n, key)
			}

			seenKeys[key] = true
			*field = strings.TrimSpace(value)

			if key == "ranked" && ranked != "yes" && ranked != "no" {
				return List{}, fmt.Errorf("%s:%d: ranked is yes or no, got %q", slug, n, ranked)
			}

			list.Unranked = ranked == "no"

			continue
		}

		if line == "" {
			continue
		}

		places++

		if list.Unranked && (strings.HasPrefix(line, "=") || line == "-") {
			return List{}, fmt.Errorf("%s:%d: an unranked list has no ties or - places", slug, n)
		}

		if tied, ok := strings.CutPrefix(line, "="); ok {
			if places == 1 {
				return List{}, fmt.Errorf("%s:%d: the first movie can't tie with the one above", slug, n)
			}

			line = strings.TrimSpace(tied)
		} else {
			rank = places
		}

		if line == "-" {
			continue
		}

		if !validID.MatchString(line) {
			return List{}, fmt.Errorf("%s:%d: %q is not an IMDb or TMDB ID", slug, n, line)
		}

		if seenIDs[line] {
			return List{}, fmt.Errorf("%s:%d: %s is listed twice", slug, n, line)
		}

		seenIDs[line] = true
		list.IDs = append(list.IDs, line)

		if list.Unranked {
			list.Ranks = append(list.Ranks, 0)
		} else {
			list.Ranks = append(list.Ranks, rank)
		}
	}

	if err := scanner.Err(); err != nil {
		return List{}, err
	}

	switch {
	case list.Name == "":
		return List{}, fmt.Errorf("%s: no name", slug)
	case list.Source == "":
		return List{}, fmt.Errorf("%s: no source", slug)
	case len(list.IDs) == 0:
		return List{}, fmt.Errorf("%s: no IDs", slug)
	}

	return list, nil
}

// All returns every official list, ordered by slug.
func All() ([]List, error) {
	entries, err := files.ReadDir(".")

	if err != nil {
		return nil, err
	}

	var all []List

	for _, entry := range entries {
		data, err := files.ReadFile(entry.Name())

		if err != nil {
			return nil, err
		}

		list, err := Parse(strings.TrimSuffix(entry.Name(), path.Ext(entry.Name())), data)

		if err != nil {
			return nil, err
		}

		all = append(all, list)
	}

	return all, nil
}
