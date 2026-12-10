// Package owncompany holds the people who founded or own a production
// company, from Wikidata, and syncs them into the database. See Own company
// in GLOSSARY.md and docs/agents/own-companies.md.
package owncompany

import (
	"bufio"
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
)

// fetched is generated from Wikidata by cmd/sync-own-companies -fetch, and
// manual holds the pairs Wikidata lacks or has wrong, kept by hand. Both are
// embedded, so the binary needs no file beside it to sync.
var (
	//go:embed own-companies.txt
	fetched []byte
	//go:embed manual.txt
	manual []byte
)

// OwnCompany is a person who founded or owns a production company, by their
// TMDB IDs.
type OwnCompany struct {
	PersonID  int
	CompanyID int
	Founded   bool
	Owned     bool
	// Person and Company are the names from Wikidata, for the file's
	// comments. Parse leaves them empty.
	Person  string
	Company string
}

func (o OwnCompany) relation() string {
	switch {
	case o.Founded && o.Owned:
		return "founded,owned"
	case o.Founded:
		return "founded"
	default:
		return "owned"
	}
}

type pair struct{ person, company int }

// All returns the pairs in both embedded files.
func All() ([]OwnCompany, error) {
	fromWikidata, err := Parse(fetched)

	if err != nil {
		return nil, fmt.Errorf("own-companies.txt: %w", err)
	}

	byHand, err := Parse(manual)

	if err != nil {
		return nil, fmt.Errorf("manual.txt: %w", err)
	}

	return merge(fromWikidata, byHand), nil
}

// merge adds the manual pairs to the fetched ones. A manual pair replaces a
// fetched pair of the same person and company.
func merge(fetched, manual []OwnCompany) []OwnCompany {
	byPair := make(map[pair]OwnCompany, len(manual))

	for _, o := range manual {
		byPair[pair{o.PersonID, o.CompanyID}] = o
	}

	all := make([]OwnCompany, 0, len(fetched)+len(manual))

	for _, o := range fetched {
		if m, ok := byPair[pair{o.PersonID, o.CompanyID}]; ok {
			o = m
			delete(byPair, pair{o.PersonID, o.CompanyID})
		}

		all = append(all, o)
	}

	for _, o := range manual {
		if _, ok := byPair[pair{o.PersonID, o.CompanyID}]; ok {
			all = append(all, o)
		}
	}

	return all
}

// Parse reads a file with a pair per line: a TMDB person ID, a TMDB company
// ID and founded, owned or founded,owned. A # starts a comment.
func Parse(data []byte) ([]OwnCompany, error) {
	var all []OwnCompany
	seen := map[pair]bool{}
	scanner := bufio.NewScanner(bytes.NewReader(data))

	for n := 1; scanner.Scan(); n++ {
		line, _, _ := strings.Cut(scanner.Text(), "#")
		fields := strings.Fields(line)

		if len(fields) == 0 {
			continue
		}

		if len(fields) != 3 {
			return nil, fmt.Errorf("line %d: want a person ID, a company ID and a relation, got %q", n, line)
		}

		person, errPerson := strconv.Atoi(fields[0])
		company, errCompany := strconv.Atoi(fields[1])

		if errPerson != nil || errCompany != nil {
			return nil, fmt.Errorf("line %d: IDs must be TMDB IDs, got %q", n, line)
		}

		o := OwnCompany{PersonID: person, CompanyID: company}

		switch fields[2] {
		case "founded":
			o.Founded = true
		case "owned":
			o.Owned = true
		case "founded,owned":
			o.Founded, o.Owned = true, true
		default:
			return nil, fmt.Errorf("line %d: relation must be founded, owned or founded,owned, got %q", n, fields[2])
		}

		if seen[pair{person, company}] {
			return nil, fmt.Errorf("line %d: person %d and company %d are listed twice", n, person, company)
		}

		seen[pair{person, company}] = true
		all = append(all, o)
	}

	return all, scanner.Err()
}

const header = `# People who founded or own a production company: a TMDB person ID, a TMDB
# company ID and founded, owned or founded,owned. Generated from Wikidata by
# go run ./cmd/sync-own-companies -fetch, so don't edit it by hand. See
# docs/agents/own-companies.md.

`

// Format writes the pairs as a file Parse reads, ordered by person and
// company ID, with the names in comments.
func Format(all []OwnCompany) []byte {
	sorted := slices.Clone(all)
	sortPairs(sorted)

	var b bytes.Buffer
	b.WriteString(header)

	for _, o := range sorted {
		fmt.Fprintf(&b, "%d %d %s # %s, %s\n", o.PersonID, o.CompanyID, o.relation(), o.Person, o.Company)
	}

	return b.Bytes()
}

func sortPairs(all []OwnCompany) {
	slices.SortFunc(all, func(a, b OwnCompany) int {
		if a.PersonID != b.PersonID {
			return a.PersonID - b.PersonID
		}

		return a.CompanyID - b.CompanyID
	})
}

// WikidataEndpoint is Wikidata's SPARQL endpoint.
const WikidataEndpoint = "https://query.wikidata.org/sparql"

// The companies with a TMDB company ID (P11806) founded by (P112) or owned
// by (P127) a person with a TMDB person ID (P4985)
const query = `SELECT ?tmdbPerson ?tmdbCompany ?prop ?personLabel ?companyLabel WHERE {
  ?company wdt:P11806 ?tmdbCompany .
  VALUES ?prop { wdt:P112 wdt:P127 }
  ?company ?prop ?person .
  ?person wdt:P4985 ?tmdbPerson .
  SERVICE wikibase:label { bd:serviceParam wikibase:language "en". }
}`

type sparqlValue struct {
	Value string `json:"value"`
}

type sparqlResponse struct {
	Results struct {
		Bindings []struct {
			TmdbPerson   sparqlValue `json:"tmdbPerson"`
			TmdbCompany  sparqlValue `json:"tmdbCompany"`
			Prop         sparqlValue `json:"prop"`
			PersonLabel  sparqlValue `json:"personLabel"`
			CompanyLabel sparqlValue `json:"companyLabel"`
		} `json:"bindings"`
	} `json:"results"`
}

// Fetch asks Wikidata at endpoint for every pair, ordered by person and
// company ID. A pair both founded and owned comes back as two rows, which it
// merges. IDs that aren't numbers, which Wikidata sometimes holds, are left
// out.
func Fetch(client *http.Client, endpoint string) ([]OwnCompany, error) {
	req, err := http.NewRequest(http.MethodGet, endpoint+"?"+url.Values{"query": {query}}.Encode(), nil)

	if err != nil {
		return nil, err
	}

	// Wikidata blocks requests without a User-Agent naming the client
	req.Header.Set("User-Agent", "movies-go/1.0 (https://github.com/believer/movies-go)")
	req.Header.Set("Accept", "application/sparql-results+json")

	resp, err := client.Do(req)

	if err != nil {
		return nil, err
	}

	// The body is only read, so closing it can't lose data
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("wikidata: %s", resp.Status)
	}

	var body sparqlResponse

	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return nil, fmt.Errorf("wikidata: %w", err)
	}

	byPair := map[pair]*OwnCompany{}

	for _, b := range body.Results.Bindings {
		person, errPerson := strconv.Atoi(b.TmdbPerson.Value)
		company, errCompany := strconv.Atoi(b.TmdbCompany.Value)

		if errPerson != nil || errCompany != nil {
			continue
		}

		o, ok := byPair[pair{person, company}]

		if !ok {
			o = &OwnCompany{PersonID: person, CompanyID: company, Person: b.PersonLabel.Value, Company: b.CompanyLabel.Value}
			byPair[pair{person, company}] = o
		}

		switch {
		case strings.HasSuffix(b.Prop.Value, "/P112"):
			o.Founded = true
		case strings.HasSuffix(b.Prop.Value, "/P127"):
			o.Owned = true
		}
	}

	all := make([]OwnCompany, 0, len(byPair))

	for _, o := range byPair {
		all = append(all, *o)
	}

	sortPairs(all)

	return all, nil
}
