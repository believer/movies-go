package types

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAwardLinkToYear(t *testing.T) {
	assert.Equal(t, "/awards/year/1991?type=academy-award", Award{Year: "1991", Type: "academy-award"}.LinkToYear())
	assert.Equal(t, "/awards/year/1991?type=bafta", Award{Year: "1991", Type: "bafta"}.LinkToYear())
	assert.Equal(t, "/awards/year/2022?type=bafta", CeremonyAwards{
		Ceremony: Ceremony{Type: "bafta"},
		Awards:   Awards{{Year: "2022"}},
	}.LinkToYear())
}

func TestGroupByCeremony(t *testing.T) {
	t.Run("groups awards by ceremony in the ceremonies' order", func(t *testing.T) {
		// BAFTAs come first, so a group order taken from the awards fails
		groups := GroupByCeremony(Awards{
			{Category: "Original Score", Type: "bafta", Year: "2022", Winner: true},
			{Category: "Best Picture", Type: "academy-award", Year: "2021"},
			{Category: "Music (Original Score)", Type: "academy-award", Year: "2021", Winner: true},
		})

		require.Len(t, groups, 2)
		assert.Equal(t, "Academy Awards", groups[0].Ceremony.Name)
		assert.Equal(t, []string{"Best Picture", "Music (Original Score)"}, categories(groups[0].Awards))
		assert.Equal(t, 1, groups[0].Wins())
		assert.Equal(t, "2021", groups[0].Year())
		assert.Equal(t, "BAFTA", groups[1].Ceremony.Name)
		assert.Equal(t, []string{"Original Score"}, categories(groups[1].Awards))
	})

	t.Run("puts the Golden Globes after the Academy Awards, and the Guldbagge Awards after the BAFTAs, then Cannes, Venice and Berlin", func(t *testing.T) {
		groups := GroupByCeremony(Awards{
			{Category: "Best Director", Type: "golden-globe"},
			{Category: "Golden Bear", Type: "berlin"},
			{Category: "Golden Lion", Type: "venice"},
			{Category: "Palme d'Or", Type: "cannes"},
			{Category: "Best Film", Type: "guldbagge"},
			{Category: "Original Score", Type: "bafta"},
			{Category: "Best Picture", Type: "academy-award"},
		})

		var types []string
		for _, g := range groups {
			types = append(types, g.Ceremony.Type)
		}

		assert.Equal(t, []string{"academy-award", "golden-globe", "bafta", "guldbagge", "cannes", "venice", "berlin"}, types)
	})

	t.Run("leaves out ceremonies without awards", func(t *testing.T) {
		groups := GroupByCeremony(Awards{{Category: "Original Score", Type: "bafta"}})

		require.Len(t, groups, 1)
		assert.Equal(t, "bafta", groups[0].Ceremony.Type)
		assert.Empty(t, GroupByCeremony(nil))
	})
}

func TestCeremonyAwardsByCategory(t *testing.T) {
	// Out of name order, and Directing split by another category, so neither
	// the awards' order nor runs of a category give the right groups
	g := CeremonyAwards{Awards: Awards{
		{Category: "Directing", Year: "2019"},
		{Category: "Best Picture", Year: "2019"},
		{Category: "Directing", Year: "2010"},
	}}

	groups := g.ByCategory()

	require.Len(t, groups, 2)
	assert.Equal(t, "Best Picture", groups[0].Category)
	assert.Equal(t, "Directing", groups[1].Category)
	assert.Equal(t, []string{"2019", "2010"}, []string{groups[1].Nominees[0].Year, groups[1].Nominees[1].Year})
}

func TestCeremonyAwardsCounts(t *testing.T) {
	g := CeremonyAwards{Awards: Awards{{Winner: true}, {}, {}}}

	assert.Equal(t, "3 nominations / 1 win", g.Counts())
	assert.Equal(t, "1 nomination", CeremonyAwards{Awards: Awards{{}}}.Counts())
}

func TestGetCeremony(t *testing.T) {
	c, ok := GetCeremony("bafta")

	assert.True(t, ok)
	assert.Equal(t, "BAFTA", c.Name)
	assert.Equal(t, "%d BAFTA wins", c.WinName)

	c, ok = GetCeremony("guldbagge")

	assert.True(t, ok)
	assert.Equal(t, "Guldbagge Awards", c.Name)

	c, ok = GetCeremony("cannes")

	assert.True(t, ok)
	assert.Equal(t, "Cannes Film Festival", c.Name)

	_, ok = GetCeremony("grammys")

	assert.False(t, ok)
}

func categories(awards Awards) []string {
	var names []string

	for _, a := range awards {
		names = append(names, a.Category)
	}

	return names
}

func TestCeremonyResult(t *testing.T) {
	oscars, _ := GetCeremony("academy-award")
	cannes, _ := GetCeremony("cannes")
	venice, _ := GetCeremony("venice")
	berlin, _ := GetCeremony("berlin")

	assert.Equal(t, "Won", oscars.Result(true))
	assert.Equal(t, "Nominated", oscars.Result(false))
	assert.Equal(t, "Won", cannes.Result(true))
	assert.Equal(t, "In competition", cannes.Result(false))
	assert.Equal(t, "In competition", venice.Result(false))
	assert.Equal(t, "In competition", berlin.Result(false))
}

func TestCeremonyTitle(t *testing.T) {
	c, _ := GetCeremony("berlin")
	assert.Equal(t, "Berlin Film Festival 2002", c.Title("2002"))
}
