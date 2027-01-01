package handlers

import (
	"believer/movies/components/list"
	"believer/movies/components/movie"
	"believer/movies/components/rating"
	"believer/movies/components/seen"
	"believer/movies/db"
	"believer/movies/services/intake"
	"believer/movies/services/tmdb"
	"believer/movies/slug"
	"believer/movies/types"
	"believer/movies/views"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
)

type MovieHandler struct {
	repo   db.MovieQuerier
	admins db.AdminQuerier
	intake *intake.Intake
}

func NewMovieHandler(repo db.MovieQuerier, admins db.AdminQuerier, intake *intake.Intake) *MovieHandler {
	return &MovieHandler{repo, admins, intake}
}

func (h *MovieHandler) GetMovieByID(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieID, err := req.ParamID("id")
	userID := req.UserID()

	if err != nil {
		return NotFound(c)
	}

	id := strconv.Itoa(movieID)
	movieData, err := h.repo.GetByID(id, userID)

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
	}

	reviewData, err := h.repo.GetReviewByMovieID(id, userID)

	if err != nil && err != sql.ErrNoRows {
		return err
	}

	isInWatchlist, err := h.repo.IsWatchlisted(id, userID)

	if err != nil {
		return err
	}

	others, err := h.repo.RatingsByOthers(id)

	if err != nil {
		return err
	}

	watchedAt, err := h.repo.SeenByUser(id, userID)

	if err != nil {
		return err
	}

	cast, hasCharacters, err := h.repo.Cast(id)

	if err != nil {
		return err
	}

	return Render(c, views.Movie(
		views.MovieProps{
			Cast:          cast,
			HasCharacters: hasCharacters,
			WatchedAt:     watchedAt,
			IsInWatchlist: isInWatchlist,
			Movie:         movieData,
			Others:        others,
			Review:        reviewData,
		}))
}

func (h *MovieHandler) GetMovieOthersSeenByID(c *fiber.Ctx) error {
	req := NewRequest(c)
	idAsInt, err := req.ParamID("id")

	if err != nil {
		return err
	}

	others, err := h.repo.RatingsByOthers(strconv.Itoa(idAsInt))

	if err != nil {
		return err
	}

	return Render(c, seen.MovieOthersSeen(seen.MovieOthersSeenProps{
		ID:     idAsInt,
		Others: others,
	}))
}

// Render the add movie page
func (h *MovieHandler) GetMovieNew(c *fiber.Ctx) error {
	req := NewRequest(c)
	var movieData types.Movie

	isAuth := req.IsAuthenticated()
	id := req.QueryInt("id")
	imdbId := req.Query("imdbId")
	userID := req.UserID()

	if !isAuth {
		return c.Redirect("/")
	}

	friends, err := h.repo.GetFriends(userID)

	if err != nil {
		return err
	}

	// A Suggested Watch fills in its movie, date and Friend
	var suggestion types.WatchSuggestion

	if suggestionID := req.QueryInt("suggestion"); suggestionID != 0 {
		suggestion, err = h.repo.GetWatchSuggestion(suggestionID, userID)

		if errors.Is(err, sql.ErrNoRows) {
			return NotFound(c)
		}

		if err != nil {
			return err
		}

		id = suggestion.MovieID
		imdbId = suggestion.ImdbID
	}

	isAdmin, err := h.admins.IsAdmin(userID)

	if err != nil {
		return err
	}

	if id == 0 {
		return Render(c, views.NewMovie(views.NewMovieProps{
			Friends:     friends,
			ImdbID:      imdbId,
			InWatchlist: false,
			IsAdmin:     isAdmin,
			Movie:       movieData,
		}))
	}

	isInWatchlist, err := h.repo.IsWatchlisted(strconv.Itoa(id), userID)

	if err != nil {
		return err
	}

	movieData, err = h.repo.GetMovieByIDSimple(id)

	if err != nil {
		return err
	}

	if imdbId == "" {
		imdbId = movieData.ImdbID
	}

	if imdbId == "" && movieData.TmdbID.Valid && movieData.TmdbID.Int64 != 0 {
		imdbId = strconv.FormatInt(movieData.TmdbID.Int64, 10)
	}

	return Render(c, views.NewMovie(views.NewMovieProps{
		Friends:     friends,
		ImdbID:      imdbId,
		InWatchlist: isInWatchlist,
		IsAdmin:     isAdmin,
		Movie:       movieData,
		Suggestion:  suggestion,
	}))
}

func (h *MovieHandler) GetMovieNewSeries(c *fiber.Ctx) error {
	options, err := h.repo.GetAllSeries()

	if err != nil {
		return err
	}

	return Render(c, list.DataList(options, "series_list"))
}

// Handle adding a movie
func (h *MovieHandler) PostMovieNew(c *fiber.Ctx) error {
	req := NewRequest(c)
	data := new(struct {
		DryRun           bool     `form:"dry_run"`
		HasWilhelmScream bool     `form:"wilhelm_scream"`
		ImdbID           string   `form:"imdb_id"`
		IsPrivateReview  bool     `form:"review_private"`
		IsWatchlist      bool     `form:"watchlist"`
		NumberInSeries   int      `form:"number_in_series"`
		Rating           string   `form:"rating"`
		Review           string   `form:"review"`
		Series           string   `form:"series"`
		Friend           []string `form:"friend"`
		NewFriends       string   `form:"new_friends"`
		Suggestion       int      `form:"suggestion"`
		WatchedAt        string   `form:"watched_at"`
	})

	if err := c.BodyParser(data); err != nil {
		return err
	}

	imdbId, err := ParseID(data.ImdbID)
	userId := req.UserID()

	if err != nil {
		return formError(c, fiber.StatusUnprocessableEntity, "#error", errUnusableID)
	}

	opts := intake.MovieOptions{WilhelmScream: data.HasWilhelmScream}

	if data.Series != "" && data.NumberInSeries != 0 {
		series := intake.SeriesEntry{Number: float64(data.NumberInSeries)}

		// Series can't be turned into an int, so it's a new series
		if seriesId, err := strconv.Atoi(data.Series); err == nil {
			series.ID = seriesId
		} else {
			series.Name = data.Series
		}

		opts.Series = &series
	}

	// Series and a movie's Wilhelm scream are shared by every user, so only
	// an admin's are kept
	if opts.WilhelmScream || opts.Series != nil {
		isAdmin, err := h.admins.IsAdmin(userId)

		if err != nil {
			return err
		}

		if !isAdmin {
			opts = intake.MovieOptions{}
		}
	}

	ref := intake.ByExternalID(imdbId)
	var movieId int

	switch {
	case data.DryRun:
		movieId, err = h.intake.EnsureMovie(ref, opts)
	case data.IsWatchlist:
		movieId, err = h.intake.AddToWatchlist(userId, ref, opts)
	default:
		watch := intake.Watch{
			WatchedAt:    ParseWatchedAt(data.WatchedAt, req.FormTimeZone(), time.Now()),
			Friends:      data.Friend,
			NewFriends:   ParseFriendNames(data.NewFriends),
			SuggestionID: data.Suggestion,
		}

		// An empty rating is none
		if data.Rating != "" {
			if watch.Rating, err = ParseRating(data.Rating); err != nil {
				return ratingError(c, "error")
			}
		}

		if !blankReview(data.Review) {
			watch.Review = &intake.Review{Content: data.Review, Private: data.IsPrivateReview}
		}

		movieId, err = h.intake.LogWatch(userId, ref, opts, watch)
	}

	switch {
	case errors.Is(err, intake.ErrAlreadyInSeries):
		return formError(c, fiber.StatusConflict, "#error", fmt.Sprintf("A movie is already number %d in the series", data.NumberInSeries))
	case errors.Is(err, intake.ErrAlreadyWatchlisted):
		return formError(c, fiber.StatusConflict, "#error", "That movie is already on your watchlist")
	case errors.Is(err, intake.ErrMovieNotFound):
		return formError(c, fiber.StatusNotFound, "#error", "We couldn't find that movie")
	case err != nil:
		return err
	}

	InvalidateStatsCache(userId)

	if NewRequest(c).Accepts("text/plain") {
		return c.SendString(strconv.Itoa(movieId))
	}

	c.Set("HX-Redirect", fmt.Sprintf("/movie/%d", movieId))

	return c.SendStatus(fiber.StatusOK)
}

func (h *MovieHandler) GetByImdbId(c *fiber.Ctx) error {
	req := NewRequest(c)
	imdbId, err := ParseID(req.Query("imdb_id"))

	if err != nil {
		return c.SendString("")
	}

	movieData, err := h.repo.GetMovieByImdbID(imdbId)

	if err != nil || movieData.ID == 0 {
		return c.SendString("")
	}

	return Render(c, views.MovieExists(movieData))
}

func (h *MovieHandler) DeleteSeenMovie(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieId, err := req.ParamID("id")
	userID := req.UserID()

	if err != nil {
		return err
	}

	watchID, err := req.ParamID("seenId")

	if err != nil {
		return err
	}

	seenId := strconv.Itoa(watchID)

	tx, err := h.repo.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	err = h.repo.DeleteSeenMovie(tx, seenId, userID)

	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}

	if err != nil {
		return err
	}

	err = tx.Commit()
	if err != nil {
		return err
	}

	InvalidateStatsCache(userID)

	return h.renderWatched(c, strconv.Itoa(movieId), userID)
}

func (h *MovieHandler) DeleteNowPlaying(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieId, err := req.ParamID("id")
	if err != nil {
		return err
	}
	movieIdStr := strconv.Itoa(movieId)
	userID := req.UserID()

	err = h.repo.DeleteNowPlayingDirect(userID, movieId)
	if err != nil {
		return err
	}

	InvalidateStatsCache(userID)

	return h.renderWatched(c, movieIdStr, userID)
}

// renderWatched renders the movie's Watched section as the movie page shows
// it, for the handlers that change it
func (h *MovieHandler) renderWatched(c *fiber.Ctx, movieID string, userID string) error {
	m, err := h.repo.GetByID(movieID, userID)
	if err != nil {
		return err
	}

	watchedAt, err := h.repo.SeenByUser(movieID, userID)
	if err != nil {
		return err
	}

	isInWatchlist, err := h.repo.IsWatchlisted(movieID, userID)
	if err != nil {
		return err
	}

	return Render(c, movie.Watched(movie.NewWatchedProps(m, watchedAt, isInWatchlist)))
}

func (h *MovieHandler) GetSeenMovie(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieId, err := req.ParamID("id")
	userId := req.UserID()

	if err != nil {
		return err
	}

	watchID, err := req.ParamID("seenId")

	if err != nil {
		return err
	}

	seenId := strconv.Itoa(watchID)

	watch, err := h.repo.GetSeenMovie(seenId, userId)

	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}

	if err != nil {
		return err
	}

	friends, err := h.repo.GetFriends(userId)

	if err != nil {
		return err
	}

	return Render(c, views.UpdateWatched(views.UpdateWatchedProps{
		Friends: friends,
		MovieId: movieId,
		SeenId:  seenId,
		Watch:   watch,
	}))
}

func (h *MovieHandler) UpdateSeenMovie(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieId, err := req.ParamID("id")
	userID := req.UserID()

	if err != nil {
		return err
	}

	watchID, err := req.ParamID("seenId")

	if err != nil {
		return err
	}

	seenID := strconv.Itoa(watchID)

	// Parse form data and watched at time
	data := new(struct {
		Friend     []string `form:"friend"`
		NewFriends string   `form:"new_friends"`
		WatchedAt  string   `form:"watched_at"`
	})

	if err := c.BodyParser(data); err != nil {
		return err
	}

	watchedAt := ParseWatchedAt(data.WatchedAt, req.FormTimeZone(), time.Now())

	err = h.repo.UpdateSeenMovie(seenID, userID, watchedAt, data.Friend, ParseFriendNames(data.NewFriends))

	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}

	if err != nil {
		return err
	}

	InvalidateStatsCache(userID)

	c.Set("HX-Redirect", fmt.Sprintf("/movie/%d", movieId))

	return c.SendStatus(fiber.StatusOK)
}

func (h *MovieHandler) CreateSeenMovie(c *fiber.Ctx) error {
	req := NewRequest(c)
	userID := req.UserID()
	id, err := req.ParamID("id")

	if err != nil {
		return err
	}

	_, err = h.intake.LogWatch(userID, intake.ByID(id), intake.MovieOptions{}, intake.Watch{WatchedAt: time.Now()})

	if errors.Is(err, intake.ErrMovieNotFound) {
		return fiber.ErrNotFound
	}

	if err != nil {
		return err
	}

	InvalidateStatsCache(userID)

	c.Set("HX-Redirect", fmt.Sprintf("/movie/%d", id))

	return c.SendStatus(fiber.StatusOK)
}

func (h *MovieHandler) HandleSearch(c *fiber.Ctx) error {
	req := NewRequest(c)
	query := req.Query("search")

	if query == "" {
		return Render(c, views.MovieSearch([]tmdb.SearchResult{}))
	}

	tmdbApi := tmdb.New("")
	movies, err := tmdbApi.Search(query)

	// Treat a failed search like one with no results
	if err != nil {
		slog.Error("failed to search TMDB", "query", query, "error", err)
		movies = tmdb.SearchMovieResponse{}
	}

	if len(movies.Results) == 0 {
		return Render(c, views.MovieSearchEmpty())
	}

	maxResults := min(max(len(movies.Results), 1), 5)

	return Render(c, views.MovieSearch(movies.Results[:maxResults]))
}

func (h *MovieHandler) DeleteRating(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieId, err := req.ParamID("id")
	userId := req.UserID()

	if err != nil {
		return err
	}

	tx, err := h.repo.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	err = h.repo.DeleteRating(tx, movieId, userId)

	if err != nil {
		return err
	}

	err = tx.Commit()
	if err != nil {
		return err
	}

	InvalidateStatsCache(userId)

	return Render(c, rating.AddRating(rating.AddRatingProps{
		MovieId: movieId,
	}))
}

// GetEditRatingForm returns the form that changes the user's Rating, starting
// from the current one
func (h *MovieHandler) GetEditRatingForm(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieId, err := req.ParamID("id")
	currentRating := req.QueryInt("rating")

	if err != nil {
		return err
	}

	return Render(c, rating.EditRating(rating.EditRatingProps{
		CurrentRating: currentRating,
		MovieId:       movieId,
	}))
}

// GetNewRatingForm returns the form that adds a Rating
func (h *MovieHandler) GetNewRatingForm(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieId, err := req.ParamID("id")

	if err != nil {
		return err
	}

	return Render(c, rating.AddRatingForm(rating.AddRatingProps{
		MovieId: movieId,
	}))
}

func (h *MovieHandler) PostRating(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieId, err := req.ParamID("id")
	userId := req.UserID()

	if err != nil {
		return err
	}

	data := new(struct {
		Rating string `form:"rating"`
	})

	if err := c.BodyParser(data); err != nil {
		return err
	}

	ratingVal, err := ParseRating(data.Rating)
	if err != nil {
		return ratingError(c, rating.ErrorID)
	}

	tx, err := h.repo.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	err = h.repo.AddRating(tx, userId, movieId, ratingVal)

	if err != nil {
		return err
	}

	err = tx.Commit()
	if err != nil {
		return err
	}

	InvalidateStatsCache(userId)

	movieRating := int64(ratingVal)

	return Render(c, rating.GetRating(rating.Props{
		MovieId: movieId,
		Rating:  movieRating,
		RatedAt: time.Now(),
	}))
}

func (h *MovieHandler) UpdateRating(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieId, err := req.ParamID("id")
	userId := req.UserID()

	if err != nil {
		return err
	}

	data := new(struct {
		Rating string `form:"rating"`
	})

	if err := c.BodyParser(data); err != nil {
		return err
	}

	ratingVal, err := ParseRating(data.Rating)
	if err != nil {
		return ratingError(c, rating.ErrorID)
	}

	err = h.repo.UpdateRating(userId, movieId, ratingVal)

	if errors.Is(err, sql.ErrNoRows) {
		return fiber.ErrNotFound
	}

	if err != nil {
		return err
	}

	InvalidateStatsCache(userId)

	return Render(c, rating.GetRating(rating.Props{
		MovieId: movieId,
		Rating:  int64(ratingVal),
		RatedAt: time.Now(),
	}))
}

// ratingError answers a form whose Rating ParseRating rejected, with the
// message in the element with ID errorID
func ratingError(c *fiber.Ctx, errorID string) error {
	return formError(c, fiber.StatusUnprocessableEntity, "#"+errorID, "Enter a rating from 1 to 10")
}

// GetMovieAwards renders the movie's awards section, with a group per
// ceremony.
func (h *MovieHandler) GetMovieAwards(c *fiber.Ctx) error {
	req := NewRequest(c)
	awards, err := h.repo.GetMovieAwards(req.Params("imdbId"))

	if err != nil {
		return err
	}

	return Render(c, views.MovieAwards(types.GroupByCeremony(awards)))
}

// UpdateMovieByID refreshes the movie from TMDB. The router puts it behind
// RequireAdmin.
func (h *MovieHandler) UpdateMovieByID(c *fiber.Ctx) error {
	req := NewRequest(c)
	userId := req.UserID()

	id, err := req.ParamID("id")

	if err != nil {
		return err
	}

	err = h.intake.RefreshMovie(id)

	if errors.Is(err, intake.ErrMovieNotFound) {
		return fiber.ErrNotFound
	}

	if err != nil {
		return err
	}

	InvalidateStatsCache(userId)

	return c.SendStatus(fiber.StatusOK)
}

func (h *MovieHandler) WatchProviders(c *fiber.Ctx) error {
	req := NewRequest(c)
	movieID, err := req.ParamID("id")
	userID := req.UserID()

	if err != nil {
		return err
	}

	storedProviders, err := h.repo.GetUserWatchProviders(userID)

	if err != nil {
		return err
	}

	movieObj, err := h.repo.GetMovieTitleAndImdbID(strconv.Itoa(movieID))

	if err != nil {
		return err
	}

	t := tmdb.New(movieObj.ImdbID)
	watchProviders, err := t.WatchProviders()

	// Treat a failed lookup like a movie with no providers
	if err != nil {
		slog.Error("failed to get TMDB watch providers", "imdbId", movieObj.ImdbID, "error", err)
		watchProviders = tmdb.MovieWatchProvidersResponse{}
	}

	hasProviders := len(watchProviders.Results.SE.Buy) > 0 || len(watchProviders.Results.SE.Rent) > 0 || len(watchProviders.Results.SE.Subscription) > 0

	// Nothing replaces the lazy section. A 404 would do the same, but the
	// browser logs it as a failed request.
	if !hasProviders {
		return c.SendString("")
	}

	// Only Swedish providers supported
	justWatchUrl := fmt.Sprintf("https://www.justwatch.com/se/film/%s", slug.Make(movieObj.Title))

	myProviders, otherProviders := splitProviders(watchProviders.Results.SE, storedProviders)

	return Render(c, views.WatchProviders(views.WatchProvidersProps{
		MissingStoredProviders: storedProviders == "",
		OtherProviders:         otherProviders,
		MyProviders:            myProviders,
		JustWatchLink:          justWatchUrl,
	}))
}

// hasProvider reports whether stored, the user's comma-separated provider
// names, holds provider's whole name, so Apple TV Store isn't Apple TV
func hasProvider(stored string, provider string) bool {
	return slices.Contains(strings.Split(stored, ","), provider)
}

// splitProviders splits a country's providers into the user's, those named
// in stored, and the rest
func splitProviders(country tmdb.ProviderCountry, stored string) (mine, others views.WatchProviderCategories) {
	split := func(providers []tmdb.Provider) (mine, others []tmdb.Provider) {
		for _, p := range providers {
			if hasProvider(stored, p.Name) {
				mine = append(mine, p)
			} else {
				others = append(others, p)
			}
		}

		return mine, others
	}

	mine.Ads, others.Ads = split(country.Ads)
	mine.Buy, others.Buy = split(country.Buy)
	mine.Free, others.Free = split(country.Free)
	mine.Rent, others.Rent = split(country.Rent)
	mine.Subscription, others.Subscription = split(country.Subscription)

	return mine, others
}

type Progress struct {
	Completed bool   `form:"completed"`
	ImdbID    string `form:"imdb_id"`
	Name      string `json:"name"`
	Position  string `json:"position"`
}

func (h *MovieHandler) PlaybackProgress(c *fiber.Ctx) error {
	var data Progress
	req := NewRequest(c)

	if err := c.BodyParser(&data); err != nil {
		return err
	}

	imdbID, err := ParseID(data.ImdbID)

	if err != nil {
		return c.SendStatus(fiber.StatusUnprocessableEntity)
	}

	userID := req.UserID()
	ref := intake.ByExternalID(imdbID)

	if data.Completed {
		_, err := h.intake.LogWatch(userID, ref, intake.MovieOptions{}, intake.Watch{WatchedAt: time.Now()})

		if err != nil {
			return err
		}

		InvalidateStatsCache(userID)
		slog.Info("Playback completed", "data", data)
	} else {
		// Convert string position to float
		positionParts := strings.Split(data.Position, ":")
		positionAsNumber := 0.0

		for i, p := range positionParts {
			n, err := strconv.Atoi(p)

			if err != nil {
				continue
			}

			switch i {
			case 0:
				positionAsNumber += 60 * float64(n)
			case 1:
				positionAsNumber += float64(n)
			case 2:
				positionAsNumber += float64(n) / 60
			}
		}

		movieId, err := h.intake.EnsureMovie(ref, intake.MovieOptions{})

		if err != nil {
			return err
		}

		err = h.repo.UpdateNowPlaying(movieId, positionAsNumber, userID)

		if err != nil {
			return err
		}

		slog.Info("Playback updated", "data", data)
	}

	return c.SendStatus(fiber.StatusOK)
}
