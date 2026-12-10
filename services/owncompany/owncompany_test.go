package owncompany

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	spielbergAmblin = OwnCompany{PersonID: 488, CompanyID: 56, Founded: true, Person: "Steven Spielberg", Company: "Amblin Entertainment"}
	kennedyAmblin   = OwnCompany{PersonID: 489, CompanyID: 56, Founded: true, Owned: true, Person: "Kathleen Kennedy", Company: "Amblin Entertainment"}
	spielbergDW     = OwnCompany{PersonID: 488, CompanyID: 7, Owned: true, Person: "Steven Spielberg", Company: "DreamWorks Pictures"}
)

func TestParse(t *testing.T) {
	t.Run("reads a pair per line, with its relation", func(t *testing.T) {
		got, err := Parse([]byte(`# A comment

488 56 founded # Steven Spielberg, Amblin Entertainment
489 56 founded,owned # Kathleen Kennedy, Amblin Entertainment
488 7 owned
`))

		require.NoError(t, err)
		assert.Equal(t, []OwnCompany{
			{PersonID: 488, CompanyID: 56, Founded: true},
			{PersonID: 489, CompanyID: 56, Founded: true, Owned: true},
			{PersonID: 488, CompanyID: 7, Owned: true},
		}, got)
	})

	for name, line := range map[string]string{
		"an unknown relation":       "488 56 directed",
		"a missing relation":        "488 56",
		"an ID that isn't a number": "488 abc founded",
		"an extra field":            "488 56 founded owned",
	} {
		t.Run("fails on "+name, func(t *testing.T) {
			_, err := Parse([]byte(line))
			assert.ErrorContains(t, err, "line 1")
		})
	}

	t.Run("fails on a pair listed twice", func(t *testing.T) {
		_, err := Parse([]byte("488 56 founded\n488 56 owned\n"))
		assert.ErrorContains(t, err, "line 2")
	})
}

func TestFormat(t *testing.T) {
	t.Run("writes pairs by person and company ID, and parses back", func(t *testing.T) {
		data := Format([]OwnCompany{kennedyAmblin, spielbergAmblin, spielbergDW})

		assert.Contains(t, string(data), `488 7 owned # Steven Spielberg, DreamWorks Pictures
488 56 founded # Steven Spielberg, Amblin Entertainment
489 56 founded,owned # Kathleen Kennedy, Amblin Entertainment
`)

		got, err := Parse(data)

		require.NoError(t, err)
		assert.Equal(t, []OwnCompany{
			{PersonID: 488, CompanyID: 7, Owned: true},
			{PersonID: 488, CompanyID: 56, Founded: true},
			{PersonID: 489, CompanyID: 56, Founded: true, Owned: true},
		}, got)
	})
}

func TestAll(t *testing.T) {
	t.Run("parses the fetched and the manual file", func(t *testing.T) {
		all, err := All()

		require.NoError(t, err)
		// Adam Sandler and Happy Madison, from Wikidata
		assert.Contains(t, all, OwnCompany{PersonID: 19292, CompanyID: 878, Founded: true, Owned: true})
		// Christopher Nolan and Syncopy, added by hand
		assert.Contains(t, all, OwnCompany{PersonID: 525, CompanyID: 9996, Founded: true})
	})
}

func TestMerge(t *testing.T) {
	t.Run("adds the manual pairs, which win over a fetched pair", func(t *testing.T) {
		fetched := []OwnCompany{
			{PersonID: 488, CompanyID: 56, Founded: true},
			{PersonID: 489, CompanyID: 56, Founded: true},
		}
		manual := []OwnCompany{
			// Wikidata has Kennedy as founder only
			{PersonID: 489, CompanyID: 56, Founded: true, Owned: true},
			{PersonID: 525, CompanyID: 9996, Founded: true},
		}

		assert.Equal(t, []OwnCompany{
			{PersonID: 488, CompanyID: 56, Founded: true},
			{PersonID: 489, CompanyID: 56, Founded: true, Owned: true},
			{PersonID: 525, CompanyID: 9996, Founded: true},
		}, merge(fetched, manual))
	})
}

func TestFetch(t *testing.T) {
	t.Run("merges a pair's founded and owned rows, and skips IDs that aren't numbers", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			assert.NotEmpty(t, r.URL.Query().Get("query"))
			assert.NotEmpty(t, r.Header.Get("User-Agent"))

			w.Header().Set("Content-Type", "application/sparql-results+json")
			w.Write([]byte(`{"results": {"bindings": [
				` + binding("488", "56", "P112", "Steven Spielberg", "Amblin Entertainment") + `,
				` + binding("489", "56", "P112", "Kathleen Kennedy", "Amblin Entertainment") + `,
				` + binding("489", "56", "P127", "Kathleen Kennedy", "Amblin Entertainment") + `,
				` + binding("488", "7", "P127", "Steven Spielberg", "DreamWorks Pictures") + `,
				` + binding("nm123", "7", "P112", "Someone", "DreamWorks Pictures") + `
			]}}`))
		}))
		defer server.Close()

		got, err := Fetch(server.Client(), server.URL)

		require.NoError(t, err)
		assert.Equal(t, []OwnCompany{spielbergDW, spielbergAmblin, kennedyAmblin}, got)
	})

	t.Run("fails on an error response", func(t *testing.T) {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusTooManyRequests)
		}))
		defer server.Close()

		_, err := Fetch(server.Client(), server.URL)

		assert.ErrorContains(t, err, "429")
	})
}

func binding(person, company, prop, personName, companyName string) string {
	value := func(v string) string { return `{"type": "literal", "value": "` + v + `"}` }

	return `{"tmdbPerson": ` + value(person) +
		`, "tmdbCompany": ` + value(company) +
		`, "prop": {"type": "uri", "value": "http://www.wikidata.org/prop/direct/` + prop + `"}` +
		`, "personLabel": ` + value(personName) +
		`, "companyLabel": ` + value(companyName) + `}`
}
