package lists

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestParse(t *testing.T) {
	t.Run("reads the header and the IDs in rank order", func(t *testing.T) {
		list, err := Parse("best-of", []byte(`name: Best of
description: The best movies.
source: Somewhere

# A comment line
tt1375666 # Inception
  27205

tt0111161
`))
		require.NoError(t, err)

		assert.Equal(t, List{
			Slug:        "best-of",
			Name:        "Best of",
			Description: "The best movies.",
			Source:      "Somewhere",
			IDs:         []string{"tt1375666", "27205", "tt0111161"},
			Ranks:       []int{1, 2, 3},
		}, list)
	})

	t.Run("gives a line starting with = the rank of the line above", func(t *testing.T) {
		list, err := Parse("best-of", []byte(`name: Best of
source: Somewhere

tt1375666
tt0111161
= tt0068646 # tied with the line above
=27205
tt0110912
`))
		require.NoError(t, err)

		assert.Equal(t, []string{"tt1375666", "tt0111161", "tt0068646", "27205", "tt0110912"}, list.IDs)
		assert.Equal(t, []int{1, 2, 2, 2, 5}, list.Ranks)
	})

	t.Run("keeps the place of a - line without a movie", func(t *testing.T) {
		list, err := Parse("best-of", []byte(`name: Best of
source: Somewhere

tt1375666
- # A TV series, which movie intake can't add
= tt0111161
tt0068646
= -
tt0110912
`))
		require.NoError(t, err)

		assert.Equal(t, []string{"tt1375666", "tt0111161", "tt0068646", "tt0110912"}, list.IDs)
		assert.Equal(t, []int{1, 2, 4, 6}, list.Ranks)
	})

	t.Run("gives an unranked list's movies no rank", func(t *testing.T) {
		list, err := Parse("best-of", []byte("name: Best of\nsource: Somewhere\nranked: no\n\ntt1375666\ntt0111161\n"))
		require.NoError(t, err)

		assert.True(t, list.Unranked)
		assert.Equal(t, []string{"tt1375666", "tt0111161"}, list.IDs)
		assert.Equal(t, []int{0, 0}, list.Ranks)
	})

	t.Run("reads ranked: yes as a ranked list", func(t *testing.T) {
		list, err := Parse("best-of", []byte("name: Best of\nsource: Somewhere\nranked: yes\n\ntt1375666\n"))
		require.NoError(t, err)

		assert.False(t, list.Unranked)
		assert.Equal(t, []int{1}, list.Ranks)
	})

	t.Run("leaves out an optional description", func(t *testing.T) {
		list, err := Parse("best-of", []byte("name: Best of\nsource: Somewhere\n\ntt1375666\n"))
		require.NoError(t, err)

		assert.Equal(t, "", list.Description)
	})

	errors := map[string]string{
		"no name":            "source: Somewhere\n\ntt1375666\n",
		"no source":          "name: Best of\n\ntt1375666\n",
		"an unknown key":     "name: Best of\nsource: Somewhere\nrank: yes\n\ntt1375666\n",
		"ranked: maybe":      "name: Best of\nsource: Somewhere\nranked: maybe\n\ntt1375666\n",
		"an unranked tie":    "name: Best of\nsource: Somewhere\nranked: no\n\ntt1375666\n= tt0111161\n",
		"an unranked place":  "name: Best of\nsource: Somewhere\nranked: no\n\ntt1375666\n-\n",
		"a repeated key":     "name: Best of\nname: Again\nsource: Somewhere\n\ntt1375666\n",
		"a line without key": "name: Best of\nsource: Somewhere\nBest\n\ntt1375666\n",
		"no IDs":             "name: Best of\nsource: Somewhere\n",
		"an invalid ID":      "name: Best of\nsource: Somewhere\n\ntt1375666 extra\n",
		"a title as ID":      "name: Best of\nsource: Somewhere\n\nInception\n",
		"a repeated ID":      "name: Best of\nsource: Somewhere\n\ntt1375666\n27205\ntt1375666\n",
		"a tie on the first": "name: Best of\nsource: Somewhere\n\n= tt1375666\n",
		"only placeholders":  "name: Best of\nsource: Somewhere\n\n-\n",
	}

	for name, data := range errors {
		t.Run("rejects a file with "+name, func(t *testing.T) {
			_, err := Parse("best-of", []byte(data))
			assert.Error(t, err)
		})
	}
}

func TestAll(t *testing.T) {
	all, err := All()
	require.NoError(t, err)

	slugs := make([]string, len(all))
	for i, list := range all {
		slugs[i] = list.Slug
	}

	assert.Subset(t, slugs, []string{"imdb-top-250", "letterboxd-top-250-fans"})
}
