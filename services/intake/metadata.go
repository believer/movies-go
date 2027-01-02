package intake

import (
	"believer/movies/services/tmdb"
	"database/sql"
	"log/slog"

	"github.com/jmoiron/sqlx"
)

type newPerson struct {
	ID             int            `db:"id"`
	Name           string         `db:"name"`
	Job            string         `db:"job"`
	Character      sql.NullString `db:"character"`
	Popularity     float64        `db:"popularity"`
	ProfilePicture sql.NullString `db:"profile_picture"`
	MovieId        int            `db:"movie_id"`
}

var crewDepartments = map[string]bool{
	"Directing":  true,
	"Writing":    true,
	"Production": true,
	"Sound":      true,
	"Camera":     true,
	"Editing":    true,
}

var crewJobs = map[string]string{
	"Screenplay":              "writer",
	"Writer":                  "writer",
	"Novel":                   "writer",
	"Original Music Composer": "composer",
	"Producer":                "producer",
	"Associate Producer":      "producer",
	"Executive Producer":      "producer",
	"Director":                "director",
	"Director of Photography": "cinematographer",
	"Editor":                  "editor",
}

func nullString(s *string) sql.NullString {
	if s == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: *s, Valid: true}
}

func addCast(tx *sqlx.Tx, movieCast tmdb.MovieCreditsResponse, movieId int) error {
	type personKey struct {
		id  int
		job string
	}

	var people []newPerson
	seen := make(map[personKey]int)
	upsert := func(p newPerson) {
		key := personKey{p.ID, p.Job}
		if idx, ok := seen[key]; ok {
			people[idx] = p
			return
		}
		seen[key] = len(people)
		people = append(people, p)
	}

	for _, cast := range movieCast.Cast {
		upsert(newPerson{
			ID:             cast.ID,
			Name:           cast.Name,
			Popularity:     cast.Popularity,
			Job:            "cast",
			Character:      nullString(cast.Character),
			ProfilePicture: nullString(cast.ProfilePath),
			MovieId:        movieId,
		})
	}

	for _, crew := range movieCast.Crew {
		if !crewDepartments[crew.Department] || crew.Job == nil {
			continue
		}
		job, ok := crewJobs[*crew.Job]
		if !ok {
			continue
		}
		upsert(newPerson{
			ID:             crew.Id,
			Name:           crew.Name,
			Popularity:     crew.Popularity,
			Job:            job,
			ProfilePicture: nullString(crew.ProfilePath),
			MovieId:        movieId,
		})
	}

	if len(people) == 0 {
		return nil
	}

	if _, err := tx.NamedExec(`
	INSERT INTO person (name, original_id, popularity, profile_picture)
	    VALUES (:name, :id, :popularity, :profile_picture)
	ON CONFLICT
	    DO NOTHING
	`, people); err != nil {
		slog.Error("Could not insert person", "err", err)
		return err
	}

	if _, err := tx.NamedExec(`
	INSERT INTO movie_person (movie_id, person_id, job, character)
	    VALUES (:movie_id, (
	            SELECT
	                id
	            FROM
	                person
	            WHERE
	                original_id = :id), :job, :character)
	ON CONFLICT (movie_id,
	    person_id,
	    job)
	    DO UPDATE SET
	        character = excluded.character
	`, people); err != nil {
		slog.Error("Could not insert movie_person", "err", err)
		return err
	}

	slog.Debug("Cast inserted")
	return nil
}

func addLanguages(tx *sqlx.Tx, id int, movie tmdb.MovieDetailsResponse) error {
	if len(movie.SpokenLanguages) == 0 {
		return nil
	}

	type Language struct {
		ISO639      string `db:"iso_639_1"`
		EnglishName string `db:"english_name"`
		Name        string `db:"name"`
		MovieId     int    `db:"movie_id"`
	}

	languages := make([]Language, len(movie.SpokenLanguages))
	for i, l := range movie.SpokenLanguages {
		languages[i] = Language{
			ISO639:      l.ISO639,
			Name:        l.Name,
			EnglishName: l.EnglishName,
			MovieId:     id,
		}
	}

	if _, err := tx.NamedExec(
		`INSERT INTO
LANGUAGE (name, english_name, iso_639_1)
    VALUES (:name, :english_name, :iso_639_1)
ON CONFLICT
    DO NOTHING`, languages,
	); err != nil {
		slog.Error("Could not insert language", "err", err)
		return err
	}

	if _, err := tx.NamedExec(
		`INSERT INTO movie_language (movie_id, language_id)
    VALUES (:movie_id, (
            SELECT
                id
            FROM
                LANGUAGE
            WHERE
                name = :name))
ON CONFLICT
    DO NOTHING`, languages,
	); err != nil {
		slog.Error("Could not insert movie_language", "err", err)
		return err
	}

	return nil
}

func addGenres(tx *sqlx.Tx, id int, movie tmdb.MovieDetailsResponse) error {
	if len(movie.Genres) == 0 {
		return nil
	}

	type Genre struct {
		Name    string `db:"name"`
		MovieId int    `db:"movie_id"`
	}

	genres := make([]Genre, len(movie.Genres))
	for i, genre := range movie.Genres {
		genres[i] = Genre{
			Name:    genre.Name,
			MovieId: id,
		}
	}

	if _, err := tx.NamedExec(`INSERT INTO genre (name)
    VALUES (:name)
ON CONFLICT (name)
    DO NOTHING`, genres); err != nil {
		slog.Error("Could not insert genre", "err", err)
		return err
	}

	if _, err := tx.NamedExec(`INSERT INTO movie_genre (movie_id, genre_id)
    VALUES (:movie_id, (
            SELECT
                id
            FROM
                genre
            WHERE
                name = :name))
ON CONFLICT
    DO NOTHING`, genres); err != nil {
		slog.Error("Could not insert movie_genre", "err", err)
		return err
	}

	return nil
}

func addCountries(tx *sqlx.Tx, id int, movie tmdb.MovieDetailsResponse) error {
	for _, c := range movie.ProductionCountries {
		_, err := tx.Exec(`
			INSERT INTO production_country (id, name)
			    VALUES ($1, $2)
			ON CONFLICT
			    DO NOTHING
    `, c.ID, c.Name)
		if err != nil {
			slog.Error("Could not insert country", "err", err)
			return err
		}

		_, err = tx.Exec(`
			INSERT INTO movie_country (movie_id, country_id)
			    VALUES ($1, $2)
			ON CONFLICT
			    DO NOTHING
    `, id, c.ID)
		if err != nil {
			slog.Error("Could not insert movie country", "err", err)
			return err
		}
	}
	return nil
}

// addProductionCompanies stores a company's country only when it is already in
// production_country, since TMDB gives companies a country code but no name. A
// company without a country gets it filled in by a later intake.
func addProductionCompanies(tx *sqlx.Tx, id int, movie tmdb.MovieDetailsResponse) error {
	for _, c := range movie.ProductionCompanies {
		var pcID int

		err := tx.Get(&pcID, `
			INSERT INTO production_company (tmdb_id, name, country)
			    VALUES ($1, $2, (
			            SELECT
			                id
			            FROM
			                production_country
			            WHERE
			                id = $3))
			ON CONFLICT (tmdb_id, name)
			    DO UPDATE SET
			        name = EXCLUDED.name,
			        country = COALESCE(production_company.country, EXCLUDED.country)
			    RETURNING
			        id
		`, c.ID, c.Name, c.OriginCountry)

		if err != nil {
			slog.Error("Could not add company", "err", err)
			return err
		}

		_, err = tx.Exec(`
			INSERT INTO movie_company (movie_id, company_id)
			    VALUES ($1, $2)
			ON CONFLICT
			    DO NOTHING
		`, id, pcID)

		if err != nil {
			slog.Error("Could not add movie company mapping", "err", err)
			return err
		}
	}

	slog.Info("Inserted production companies")
	return nil
}
