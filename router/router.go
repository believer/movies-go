package router

import (
	"believer/movies/db"
	h "believer/movies/handlers"
	"believer/movies/services/importer"
	"believer/movies/services/intake"
	"believer/movies/services/tmdb"

	"github.com/gofiber/fiber/v2"
)

func redirectToHome(c *fiber.Ctx) error {
	return c.Redirect("/")
}

func registerTaxonomy(app *fiber.App, path string, list, stats, get fiber.Handler) {
	g := app.Group(path)
	g.Get("/", list)
	g.Get("/stats", stats)
	g.Get("/:id", get)
}

func SetupRoutes(app *fiber.App) {
	movieIntake := intake.New(db.Client, tmdb.Client{})
	adminRepo := db.NewAdminRepository(db.Client)
	adminHandler := h.NewAdminHandler(adminRepo, movieIntake)
	nowPlayingRepo := db.NewNowPlayingRepository(db.Client)

	app.Get("/health", h.NewHealthHandler().GetHealth)
	app.Get("/", h.NewFeedHandler(db.NewFeedRepository(db.Client), nowPlayingRepo, tmdb.New("")).GetFeed)

	// Auth — one rate limit for login and signup so neither adds tries to the other's
	authHandler := h.NewAuthHandler(db.NewAuthRepository(db.Client))
	limitAuth := h.LimitAuth()
	app.Get("/login", authHandler.GetLogin)
	app.Post("/login", limitAuth, authHandler.Login)
	app.Post("/logout", authHandler.Logout)
	app.Get("/signup", authHandler.GetSignup)
	app.Post("/signup", limitAuth, authHandler.Signup)

	// Watchlist
	watchlistGroup := app.Group("/watchlist")
	watchlistHandler := h.NewWatchlistHandler(db.NewWatchlistRepository(db.Client))
	watchlistGroup.Get("/", watchlistHandler.GetWatchlist)
	watchlistGroup.Get("/movies", watchlistHandler.GetWatchlistMovies)
	watchlistGroup.Get("/unreleased-movies", watchlistHandler.GetWatchlistUnreleasedMovies)
	watchlistGroup.Delete("/:id", h.RequireAuth, watchlistHandler.DeleteFromWatchlist)

	// Movies
	movieGroup := app.Group("/movie")
	movieRepo := db.NewMovieRepository(db.Client)
	movieHandler := h.NewMovieHandler(movieRepo, adminRepo, movieIntake)

	movieGroup.Get("/", redirectToHome)
	movieGroup.Get("/imdb", movieHandler.GetByImdbId)
	movieGroup.Get("/search", h.RequireAuth, movieHandler.HandleSearch)
	movieGroup.Get("/new", movieHandler.GetMovieNew)
	movieGroup.Get("/new/series", h.RequireAuth, movieHandler.GetMovieNewSeries)
	// TODO: Should really be post to /movie
	movieGroup.Post("/new", h.RequireAuth, movieHandler.PostMovieNew)

	movieGroup.Get("/:id", movieHandler.GetMovieByID)
	movieGroup.Patch("/:id", adminHandler.RequireAdmin, movieHandler.UpdateMovieByID)
	movieGroup.Get("/:imdbId/awards", movieHandler.GetMovieAwards)
	movieGroup.Get("/:id/seen/others", movieHandler.GetMovieOthersSeenByID)
	movieGroup.Post("/:id/seen", h.RequireAuth, movieHandler.CreateSeenMovie)
	movieGroup.Delete("/:id/seen/:seenId", h.RequireAuth, movieHandler.DeleteSeenMovie)
	movieGroup.Delete("/:id/now-playing", h.RequireAuth, movieHandler.DeleteNowPlaying)
	movieGroup.Get("/:id/seen/:seenId/edit", h.RequireAuth, movieHandler.GetSeenMovie)
	movieGroup.Put("/:id/seen/:seenId/edit", h.RequireAuth, movieHandler.UpdateSeenMovie)

	movieGroup.Get("/:id/rating/new", h.RequireAuth, movieHandler.GetNewRatingForm)
	movieGroup.Get("/:id/rating/edit", h.RequireAuth, movieHandler.GetEditRatingForm)
	movieGroup.Post("/:id/rating", h.RequireAuth, movieHandler.PostRating)
	movieGroup.Put("/:id/rating", h.RequireAuth, movieHandler.UpdateRating)
	movieGroup.Delete("/:id/rating", h.RequireAuth, movieHandler.DeleteRating)

	movieGroup.Get("/:id/watch-providers", h.RequireAuth, movieHandler.WatchProviders)

	// Review
	reviewGroup := app.Group("/review", h.RequireAuth)
	reviewHandler := h.NewReviewHandler(db.NewReviewRepository(db.Client))
	reviewGroup.Get("/new", reviewHandler.AddMovieReview)
	reviewGroup.Post("/new", reviewHandler.InsertMovieReview)
	reviewGroup.Get("/:id/edit", reviewHandler.EditMovieReview)
	reviewGroup.Put("/:id", reviewHandler.UpdateMovieReview)
	reviewGroup.Delete("/:id", reviewHandler.DeleteMovieReview)

	// Year & Person
	yearGroup := app.Group("/year")
	yearGroup.Get("/", redirectToHome)
	yearGroup.Get("/:year", h.NewYearsHandler(db.NewYearsRepository(db.Client)).GetMoviesByYear)

	personGroup := app.Group("/person")
	personGroup.Get("/", redirectToHome)
	personGroup.Get("/:id", h.NewPersonHandler(db.NewPersonRepository(db.Client)).GetPersonByID)

	// Taxonomies
	genreHandler := h.NewGenreHandler(db.NewGenreRepository(db.Client))
	registerTaxonomy(app, "/genre", genreHandler.ListGenres, genreHandler.GetGenreStats, genreHandler.GetGenre)

	languageHandler := h.NewLanguageHandler(db.NewLanguageRepository(db.Client))
	registerTaxonomy(app, "/language", languageHandler.ListLanguages, languageHandler.GetLanguageStats, languageHandler.GetLanguage)

	companyHandler := h.NewProductionCompanyHandler(db.NewProductionCompanyRepository(db.Client))
	registerTaxonomy(app, "/production-company", companyHandler.ListProductionCompanies, companyHandler.GetProductionCompanyStats, companyHandler.GetProductionCompany)

	countryHandler := h.NewProductionCountryHandler(db.NewProductionCountryRepository(db.Client))
	registerTaxonomy(app, "/production-country", countryHandler.ListProductionCountries, countryHandler.GetProductionCountryStats, countryHandler.GetProductionCountry)

	// Locations — private to the logged-in user
	locationRepo := db.NewLocationRepository(db.Client)
	locationHandler := h.NewLocationHandler(locationRepo)
	locationGroup := app.Group("/location", h.RequireAuth)
	locationGroup.Get("/", locationHandler.ListLocations)
	locationGroup.Get("/stats", locationHandler.GetLocationStats)
	locationGroup.Get("/:id", locationHandler.GetLocation)

	// Awards
	awardsGroup := app.Group("/awards")
	awardsHandler := h.NewAwardsHandler(db.NewAwardsRepository(db.Client))
	awardsGroup.Get("/", redirectToHome)
	awardsGroup.Get("/:awards", awardsHandler.GetMoviesByNumberOfAwards)
	awardsGroup.Get("/year/:year", awardsHandler.GetAwardsByYear)

	// Rating
	ratingGroup := app.Group("/rating")
	ratingGroup.Get("/", redirectToHome)
	ratingGroup.Get("/:rating", h.NewRatingsHandler(db.NewRatingsRepository(db.Client)).GetMoviesByRating)

	// Stats
	statsGroup := app.Group("/stats")
	statsHandler := h.NewStatsHandler(db.NewStatsRepository(db.Client))
	statsGroup.Get("/", statsHandler.GetStats)
	statsGroup.Get("/ratings", statsHandler.GetRatingsByYear)
	statsGroup.Get("/wilhelm-scream", statsHandler.GetWilhelmScream)
	statsGroup.Get("/ratings/:year", statsHandler.GetRatingsForYear)
	statsGroup.Get("/by-month", statsHandler.GetThisYearByMonth)
	statsGroup.Get("/by-weekday", statsHandler.GetThisYearByWeekday)
	statsGroup.Get("/movies-by-year", statsHandler.GetMoviesByYearStat)
	statsGroup.Get("/highest-ranked-person", statsHandler.GetHighestRankedPersonByJob)
	statsGroup.Get("/best-of-the-year", statsHandler.GetBestOfTheYear)
	statsGroup.Get("/most-watched-person/:job", statsHandler.GetMostWatchedByJob)
	statsGroup.Get("/seen-with", h.RequireAuth, statsHandler.GetSeenWith)
	statsGroup.Get("/hot-takes", statsHandler.GetHotTakes)
	statsGroup.Get("/streaks", statsHandler.GetStreaks)
	statsGroup.Get("/actor-director-pairs", statsHandler.GetActorDirectorPairs)
	statsGroup.Get("/own-productions", statsHandler.GetOwnProductions)
	statsGroup.Get("/most-watched-series", statsHandler.GetMostWatchedSeries)

	// Series
	seriesRepo := db.NewSeriesRepository(db.Client)
	app.Group("/series").Get("/:id", h.NewSeriesHandler(seriesRepo).GetSeries)

	// Settings, Inbox & Profiles of linked Friends
	friendRepo := db.NewFriendRepository(db.Client)
	h.SettingsRoutes(
		app.Group("/settings", h.RequireAuth),
		h.NewSettingsHandler(db.NewSettingsRepository(db.Client), adminRepo, friendRepo, locationRepo, importer.New(db.Client, movieIntake, tmdb.New(""))),
	)
	h.InboxRoutes(app.Group("/inbox", h.RequireAuth), h.NewInboxHandler(friendRepo))
	app.Get("/friend/:id", h.RequireAuth, h.NewProfileHandler(db.NewProfileRepository(db.Client)).GetProfile)

	// Now playing
	nowPlayingGroup := app.Group("/now-playing")
	nowPlayingHandler := h.NewNowPlayingHandler(nowPlayingRepo, movieRepo, movieIntake)
	nowPlayingGroup.Get("/", nowPlayingHandler.GetNowPlaying)
	nowPlayingGroup.Get("/manage", nowPlayingHandler.GetManage)
	nowPlayingGroup.Post("/manage", h.RequireAuth, nowPlayingHandler.PostManage)
	nowPlayingGroup.Put("/:id", h.RequireAuth, nowPlayingHandler.PutNowPlaying)
	nowPlayingGroup.Delete("/:id", h.RequireAuth, nowPlayingHandler.DeleteNowPlaying)

	// Lists
	listGroup := app.Group("/list")
	listHandler := h.NewListHandler(db.NewListRepository(db.Client))
	listGroup.Get("/", listHandler.GetLists)
	listGroup.Get("/:id", listHandler.GetListById)
	movieGroup.Get("/:id/lists", listHandler.GetListsByMovieId)

	// Admin
	adminGroup := app.Group("/admin", adminHandler.RequireAdmin)
	adminGroup.Get("/", adminHandler.GetAdmin)
	adminGroup.Get("/movies", adminHandler.SearchMovies)
	adminGroup.Post("/movie/:id/refresh", adminHandler.RefreshMovie)
	adminGroup.Post("/stale/refresh", adminHandler.RefreshStaleMovies)
	h.AdminSeriesRoutes(adminGroup, h.NewAdminSeriesHandler(seriesRepo))

	// Webhooks
	app.Group("/hooks", h.RequireAuth).Post("/playback", movieHandler.PlaybackProgress)
}
