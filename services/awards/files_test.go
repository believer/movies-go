package awards

import (
	"encoding/csv"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

var (
	imdbID = regexp.MustCompile(`^tt\d{7,8}$`)
	// A trailing "(…)" holds a film's original title, or the song for a
	// BAFTA Original Song
	trailingParens = regexp.MustCompile(`\s*\([^()]*\)$`)
	// What's left of a name like "Ring Lardner, Jr." split on ", "
	nameFragment = regexp.MustCompile(`^(\p{L}\.?|Jr\.?|Sr\.?|II|III|IV)$`)
)

// TestFiles checks every award file for the mistakes that lose an award or
// put it on another movie. Named films are checked for repeated rows even
// when they have no FilmId yet.
func TestFiles(t *testing.T) {
	headers := map[string]string{
		"oscars.csv":        "Year,CanonicalCategory,Category,Film,FilmId,Nominees,Winner,Detail",
		"golden-globes.csv": "Year,Category,Film,FilmId,Nominees,Winner,Detail",
	}

	for _, c := range ceremonies {
		t.Run(c.file, func(t *testing.T) {
			data, err := files.ReadFile(c.file)
			require.NoError(t, err)

			rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
			require.NoError(t, err)

			header, ok := headers[c.file]
			if !ok {
				header = "Year,Category,Film,FilmId,Nominees,Winner"
			}

			require.Equal(t, header, strings.Join(rows[0], ","), "header")

			fields := map[string]int{}
			for i, name := range rows[0] {
				fields[name] = i
			}

			titles := map[string]string{}
			seen := map[string]int{}

			for i, r := range rows[1:] {
				// The header is line 1
				line := i + 2
				problem := func(format string, args ...any) {
					t.Errorf("line %d: %s", line, fmt.Sprintf(format, args...))
				}

				id, title, nominees := r[fields["FilmId"]], r[fields["Film"]], r[fields["Nominees"]]

				if id != "" && !imdbID.MatchString(id) {
					problem("FilmId %q isn't an IMDb ID", id)
				}

				// The files mark a loss as FALSE or leave it empty
				if w := r[fields["Winner"]]; w != "TRUE" && w != "FALSE" && w != "" {
					problem("Winner %q isn't TRUE, FALSE or empty", w)
				}

				if title != "" {
					key := strings.Join(r, "\x00")
					if first, ok := seen[key]; ok {
						problem("repeats line %d", first)
					} else {
						seen[key] = line
					}
				}

				if id == "" {
					continue
				}

				if strings.Contains(nominees, "|") || strings.Contains(nominees, " and ") {
					problem("Nominees %q separates names with something other than \", \"", nominees)
				}

				for _, n := range strings.Split(nominees, ", ") {
					if nameFragment.MatchString(n) {
						problem("nominee %q is part of a name split on \", \" (in %q)", n, nominees)
					}
				}

				if other, ok := titles[id]; ok && sameTitle(other) != sameTitle(title) {
					problem("FilmId %s is %q here and %q above", id, title, other)
				} else if !ok {
					titles[id] = title
				}

			}
		})
	}
}

// sameTitle normalizes a title so the same film's titles in a file compare
// equal: case, runs of spaces and an original title or song in parentheses
// at the end don't count.
func sameTitle(title string) string {
	return strings.ToLower(strings.Join(strings.Fields(trailingParens.ReplaceAllString(title, "")), " "))
}
