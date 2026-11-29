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
	// IDs are IMDb (tt…) or TMDB IDs, ranked by their place in the file
	IDs []string
}

var validID = regexp.MustCompile(`^(tt[0-9]+|[0-9]+)$`)

// Parse reads a list file. It starts with "key: value" lines for name,
// description (optional) and source, then a blank line, then one ID per
// line. A # starts a comment, such as the movie's title after its ID.
func Parse(slug string, data []byte) (List, error) {
	list := List{Slug: slug}
	header := map[string]*string{"name": &list.Name, "description": &list.Description, "source": &list.Source}
	seenKeys := map[string]bool{}
	seenIDs := map[string]bool{}
	inHeader := true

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
				return List{}, fmt.Errorf("%s:%d: expected name, description or source, got %q", slug, n, line)
			}

			if seenKeys[key] {
				return List{}, fmt.Errorf("%s:%d: %s given twice", slug, n, key)
			}

			seenKeys[key] = true
			*field = strings.TrimSpace(value)

			continue
		}

		if line == "" {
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
