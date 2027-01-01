package awards

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Marriage Story's Academy Awards, Golden Globes, BAFTAs, Guldbagge Awards and
// Venice Golden Lion, once added. Only Noah Baumbach is among its people.
var (
	marriageStoryOscars = []award{
		{Type: "academy-award", Year: "2019", Name: "Best Picture"},
		{Type: "academy-award", Year: "2019", Name: "Writing (Original Screenplay)", Person: text("Noah Baumbach"), Matched: text("Noah Baumbach")},
	}
	marriageStoryGoldenGlobes = []award{
		{Type: "golden-globe", Year: "2020", Name: "Best Motion Picture – Drama"},
		{Type: "golden-globe", Year: "2020", Name: "Best Screenplay", Person: text("Noah Baumbach"), Matched: text("Noah Baumbach")},
	}
	marriageStoryBaftas = []award{
		{Type: "bafta", Year: "2020", Name: "Original Screenplay", Person: text("Noah Baumbach"), Matched: text("Noah Baumbach")},
	}
	marriageStoryGuldbagge = []award{
		{Type: "guldbagge", Year: "2020", Name: "Best Foreign Film"},
	}
	marriageStoryVenice = []award{
		{Type: "venice", Year: "2019", Name: "Golden Lion"},
	}
)

// What syncing the stale awards changes, in the order of the CSVs
var (
	oscarChanges = []Change{
		{Added: true, Movie: "Marriage Story", Award: "2019 Best Picture"},
		{Added: true, Movie: "Marriage Story", Award: "2019 Writing (Original Screenplay): Noah Baumbach"},
		{Added: true, Movie: "Barbie", Award: "2023 Actor in a Supporting Role: Ryan Gosling"},
		{Added: true, Movie: "Barbie", Award: "2023 Costume Design"},
		{Added: true, Movie: "Barbie", Award: "2023 Music (Original Song): I'm Just Ken"},
		{Movie: "Barbie", Award: "2023 Music (Original Song): What Was I Made For?", Winner: true, Updates: []string{"winner: no → yes"}},
		{Added: true, Movie: "Barbie", Award: "2023 Best Picture"},
		{Added: true, Movie: "Barbie", Award: "2023 Art Direction"},
		{Added: true, Movie: "Barbie", Award: "2023 Writing (Adapted Screenplay): Greta Gerwig"},
	}
	goldenGlobeChanges = []Change{
		{Added: true, Movie: "Marriage Story", Award: "2020 Best Motion Picture – Drama"},
		{Added: true, Movie: "Marriage Story", Award: "2020 Best Screenplay: Noah Baumbach"},
		{Added: true, Movie: "Barbie", Award: "2024 Best Motion Picture – Musical or Comedy"},
		{Added: true, Movie: "Barbie", Award: "2024 Best Actress – Musical or Comedy: Margot Robbie"},
		{Added: true, Movie: "Barbie", Award: "2024 Best Supporting Actor: Ryan Gosling"},
		{Added: true, Movie: "Barbie", Award: "2024 Best Director: Greta Gerwig"},
		{Added: true, Movie: "Barbie", Award: "2024 Best Screenplay: Greta Gerwig"},
		{Added: true, Movie: "Barbie", Award: "2024 Best Original Song: What Was I Made For?", Winner: true},
		{Added: true, Movie: "Barbie", Award: "2024 Best Original Song: Dance the Night"},
		{Added: true, Movie: "Barbie", Award: "2024 Best Original Song: I'm Just Ken"},
	}
	baftaChanges = []Change{
		{Added: true, Movie: "Marriage Story", Award: "2020 Original Screenplay: Noah Baumbach"},
		{Movie: "Barbie", Award: "2024 Leading Actress: Margot Robbie", Updates: []string{"person: linked to the movie's person"}},
		{Movie: "Barbie", Award: "2024 Supporting Actor: Ryan Gosling", Updates: []string{"winner: yes → no"}},
		{Added: true, Movie: "Barbie", Award: "2024 Original Screenplay: Greta Gerwig"},
		{Added: true, Movie: "Barbie", Award: "2024 Costume Design: Jacqueline Durran"},
	}
	guldbaggeChanges = []Change{
		{Added: true, Movie: "Marriage Story", Award: "2020 Best Foreign Film"},
	}
	veniceChanges = []Change{
		{Added: true, Movie: "Marriage Story", Award: "2019 Golden Lion"},
	}
)

func TestSync(t *testing.T) {
	t.Run("adds the awards of every movie in the database", func(t *testing.T) {
		db := setup(t)
		exec(t, db, staleOscar)
		exec(t, db, staleBaftas)

		// The CSVs' rows without an IMDb ID would match a movie without one
		exec(t, db, `INSERT INTO movie (id, title, imdb_id) VALUES (3, 'The Kingdom', '')`)

		reports, err := Sync(db, nil)
		require.NoError(t, err)

		assert.Equal(t, []Report{
			{Ceremony: "Academy Awards", Checked: 14, Added: 8, Updated: 1, Changes: oscarChanges},
			{Ceremony: "Golden Globes", Checked: 14, Added: 10, Changes: goldenGlobeChanges},
			{Ceremony: "BAFTAs", Checked: 10, Added: 3, Updated: 2, Changes: baftaChanges},
			{Ceremony: "Guldbagge Awards", Checked: 1, Added: 1, Changes: guldbaggeChanges},
			{Ceremony: "Cannes Film Festival"},
			{Ceremony: "Venice Film Festival", Checked: 1, Added: 1, Changes: veniceChanges},
			{Ceremony: "Berlin Film Festival"},
		}, reports)

		assert.Equal(t, barbieOscars, awardsOf(t, db, barbie, "academy-award"))
		assert.Equal(t, barbieBaftas, awardsOf(t, db, barbie, "bafta"))
		assert.Equal(t, marriageStoryOscars, awardsOf(t, db, marriageStory, "academy-award"))
		assert.Equal(t, marriageStoryGoldenGlobes, awardsOf(t, db, marriageStory, "golden-globe"))
		assert.Equal(t, marriageStoryBaftas, awardsOf(t, db, marriageStory, "bafta"))
		assert.Equal(t, marriageStoryGuldbagge, awardsOf(t, db, marriageStory, "guldbagge"))
		assert.Equal(t, marriageStoryVenice, awardsOf(t, db, marriageStory, "venice"))
		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM award WHERE imdb_id = ''`))
	})

	t.Run("syncs only the selected ceremonies and reports the rest as skipped", func(t *testing.T) {
		db := setup(t)
		exec(t, db, staleOscar)
		exec(t, db, staleBaftas)

		reports, err := Sync(db, nil, "oscars")
		require.NoError(t, err)

		assert.Equal(t, []Report{
			{Ceremony: "Academy Awards", Checked: 14, Added: 8, Updated: 1, Changes: oscarChanges},
			{Ceremony: "Golden Globes", Skipped: true},
			{Ceremony: "BAFTAs", Skipped: true},
			{Ceremony: "Guldbagge Awards", Skipped: true},
			{Ceremony: "Cannes Film Festival", Skipped: true},
			{Ceremony: "Venice Film Festival", Skipped: true},
			{Ceremony: "Berlin Film Festival", Skipped: true},
		}, reports)

		assert.Equal(t, barbieOscars, awardsOf(t, db, barbie, "academy-award"))
		assert.NotEqual(t, barbieBaftas, awardsOf(t, db, barbie, "bafta"))
	})

	t.Run("keeps a ceremony's award apart from another's of the same name, year and person", func(t *testing.T) {
		db := setup(t)
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'Sinners', 'tt31193180', '2025-04-16');
INSERT INTO person (id, name, original_id) VALUES (6, 'Ryan Coogler', 6);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (3, 6, 'director');

-- A stored Golden Globe win, which the BAFTA nomination of the same name
-- would overwrite
INSERT INTO award (name, imdb_id, winner, year, person, person_id, type)
    VALUES ('Best Director', 'tt31193180', true, '2026', 'Ryan Coogler', 6, 'golden-globe');
`)

		_, err := Sync(db, nil, "baftas")
		require.NoError(t, err)

		assert.Equal(t, []award{
			{Type: "golden-globe", Year: "2026", Name: "Best Director", Winner: true, Person: text("Ryan Coogler"), Matched: text("Ryan Coogler")},
		}, awardsOf(t, db, "tt31193180", "golden-globe"))
		assert.Contains(t, awardsOf(t, db, "tt31193180", "bafta"),
			award{Type: "bafta", Year: "2026", Name: "Best Director", Person: text("Ryan Coogler"), Matched: text("Ryan Coogler")})
	})

	t.Run("updates a ceremony's award beside another's of the same name, year and person, and changes nothing when synced again", func(t *testing.T) {
		db := setup(t)
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date) VALUES (3, 'Sinners', 'tt31193180', '2025-04-16');
INSERT INTO person (id, name, original_id) VALUES (6, 'Ryan Coogler', 6);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (3, 6, 'director');

-- The Golden Globe as synced, and a stale BAFTA win the sync corrects
INSERT INTO award (name, imdb_id, winner, year, person, person_id, type)
    VALUES ('Best Director', 'tt31193180', false, '2026', 'Ryan Coogler', 6, 'golden-globe'),
        ('Best Director', 'tt31193180', true, '2026', 'Ryan Coogler', 6, 'bafta');
`)

		reports, err := Sync(db, nil, "golden-globes", "baftas")
		require.NoError(t, err)

		assert.Contains(t, reports[2].Changes, Change{Movie: "Sinners", Award: "2026 Best Director: Ryan Coogler", Updates: []string{"winner: yes → no"}})
		assert.NotContains(t, reports[1].Changes, Change{Movie: "Sinners", Award: "2026 Best Director: Ryan Coogler"})

		reports, err = Sync(db, nil, "golden-globes", "baftas")
		require.NoError(t, err)

		for _, r := range reports {
			assert.Zero(t, r.Added+r.Updated, r.Ceremony)
		}
	})

	t.Run("rejects an unknown ceremony", func(t *testing.T) {
		_, err := Sync(setup(t), nil, "grammys")

		assert.ErrorContains(t, err, `unknown ceremony "grammys"`)
	})

	t.Run("changes nothing when synced again", func(t *testing.T) {
		db := setup(t)

		_, err := Sync(db, nil)
		require.NoError(t, err)

		// xmin is the transaction that last wrote a row
		var before []string
		require.NoError(t, db.Select(&before, `SELECT id || ' ' || xmin FROM award ORDER BY id`))

		reports, err := Sync(db, nil)
		require.NoError(t, err)

		assert.Equal(t, []Report{
			{Ceremony: "Academy Awards", Checked: 14},
			{Ceremony: "Golden Globes", Checked: 14},
			{Ceremony: "BAFTAs", Checked: 10},
			{Ceremony: "Guldbagge Awards", Checked: 1},
			{Ceremony: "Cannes Film Festival"},
			{Ceremony: "Venice Film Festival", Checked: 1},
			{Ceremony: "Berlin Film Festival"},
		}, reports)

		var after []string
		require.NoError(t, db.Select(&after, `SELECT id || ' ' || xmin FROM award ORDER BY id`))
		assert.Equal(t, before, after, "no award is added or rewritten")
	})

	t.Run("matches BAFTA rows without an IMDb ID by title and release year", func(t *testing.T) {
		db := setup(t)

		// A movie without an IMDb ID sits before the title matches so an
		// unguarded imdb_id = '' query would pick it first.
		// Rock Paper Scissors (2025 BAFTA) matches case-insensitively on its
		// 2024 release. Hungry Minds (1949 BAFTA) has the ceremony year
		// instead of year-1, so it does not match. Dangerous Curves (1956
		// Golden Globe) and Che (2008 Cannes) belong to ceremonies without
		// title matching, so their FilmId-less rows are ignored.
		exec(t, db, `
INSERT INTO movie (id, title, imdb_id, release_date)
    VALUES (3, 'The Kingdom', '', NULL),
        (4, 'rock paper scissors', 'tt0000004', '2024-03-01'),
        (5, 'Hungry Minds', 'tt0000005', '1949-09-30'),
        (6, 'Dangerous Curves', 'tt0000006', '1955-01-01'),
        (7, 'Che', 'tt0000007', '2007-01-01');
INSERT INTO person (id, name, original_id) VALUES (6, 'Rosie Holsworth', 6);
INSERT INTO movie_person (movie_id, person_id, job) VALUES (4, 6, 'producer');
`)

		reports, err := Sync(db, nil)
		require.NoError(t, err)

		assert.Equal(t, []award{
			{Type: "bafta", Year: "2025", Name: "British Short Film", Winner: true, Person: text("Rosie Holsworth"), Matched: text("Rosie Holsworth")},
		}, awardsOf(t, db, "tt0000004", "bafta"))
		assert.Contains(t, reports[2].Changes, Change{
			Added:  true,
			Movie:  "rock paper scissors",
			Award:  "2025 British Short Film: Rosie Holsworth",
			Winner: true,
		})
		assert.Empty(t, awardsOf(t, db, "tt0000005", "bafta"))
		assert.Empty(t, awardsOf(t, db, "tt0000006", "golden-globe"))
		assert.Empty(t, awardsOf(t, db, "tt0000007", "cannes"))
		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM award WHERE imdb_id = ''`))

		// Syncing again adds or updates nothing
		reports, err = Sync(db, nil)
		require.NoError(t, err)

		for _, r := range reports {
			assert.Zero(t, r.Added+r.Updated, r.Ceremony)
		}
	})
}

func TestProgress(t *testing.T) {
	db := setup(t)
	exec(t, db, staleOscar)

	type call struct {
		Report
		Total int
	}

	var calls []call

	_, err := Plan(db, func(r Report, total int) {
		calls = append(calls, call{r, total})
	})
	require.NoError(t, err)

	require.Len(t, calls, 14+1+14+1+10+1+1+1+1+1+1+1, "a call before each ceremony's first row and after each row")

	assert.Equal(t, call{Report{Ceremony: "Academy Awards"}, 14}, calls[0])
	assert.Equal(t, 1, calls[1].Checked)
	assert.Equal(t, call{Report{Ceremony: "Academy Awards", Checked: 14, Added: 8, Updated: 1, Changes: oscarChanges}, 14}, calls[14])
	assert.Equal(t, call{Report{Ceremony: "Golden Globes"}, 14}, calls[15])
	assert.Equal(t, call{Report{Ceremony: "Golden Globes", Checked: 14, Added: 10, Changes: goldenGlobeChanges}, 14}, calls[29])
	assert.Equal(t, call{Report{Ceremony: "BAFTAs"}, 10}, calls[30])
	assert.Equal(t, 5, calls[40].Added)
	assert.Len(t, calls[40].Changes, 5)
	assert.Equal(t, call{Report{Ceremony: "Guldbagge Awards"}, 1}, calls[41])
	assert.Equal(t, call{Report{Ceremony: "Cannes Film Festival"}, 0}, calls[43])
	assert.Equal(t, call{Report{Ceremony: "Venice Film Festival"}, 1}, calls[44])
	assert.Equal(t, call{Report{Ceremony: "Berlin Film Festival"}, 0}, calls[46])
}

// The BAFTAs when none are stored
var plannedBaftas = []Change{
	{Added: true, Movie: "Marriage Story", Award: "2020 Original Screenplay: Noah Baumbach"},
	{Added: true, Movie: "Barbie", Award: "2024 Leading Actress: Margot Robbie"},
	{Added: true, Movie: "Barbie", Award: "2024 Supporting Actor: Ryan Gosling"},
	{Added: true, Movie: "Barbie", Award: "2024 Original Screenplay: Greta Gerwig"},
	{Added: true, Movie: "Barbie", Award: "2024 Costume Design: Jacqueline Durran"},
}

func TestPlan(t *testing.T) {
	t.Run("reports what a sync would change, and writes nothing", func(t *testing.T) {
		db := setup(t)
		exec(t, db, staleOscar)

		reports, err := Plan(db, nil)
		require.NoError(t, err)

		assert.Equal(t, []Report{
			{Ceremony: "Academy Awards", Checked: 14, Added: 8, Updated: 1, Changes: oscarChanges},
			{Ceremony: "Golden Globes", Checked: 14, Added: 10, Changes: goldenGlobeChanges},
			{Ceremony: "BAFTAs", Checked: 10, Added: 5, Changes: plannedBaftas},
			{Ceremony: "Guldbagge Awards", Checked: 1, Added: 1, Changes: guldbaggeChanges},
			{Ceremony: "Cannes Film Festival"},
			{Ceremony: "Venice Film Festival", Checked: 1, Added: 1, Changes: veniceChanges},
			{Ceremony: "Berlin Film Festival"},
		}, reports)

		assert.Equal(t, 1, count(t, db, `SELECT count(*) FROM award`))
		assert.Equal(t, 0, count(t, db, `SELECT count(*) FROM award WHERE winner`), "the stored song is left as it was")
	})
}
