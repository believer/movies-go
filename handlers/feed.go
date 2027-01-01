package handlers

import (
	"believer/movies/db"
	"believer/movies/services/tmdb"
	"believer/movies/types"
	"believer/movies/views"
	"log/slog"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
)

// MovieSearcher searches TMDB for movies to add to the diary. tmdb.Tmdb
// implements it.
type MovieSearcher interface {
	Search(query string) (tmdb.SearchMovieResponse, error)
}

type FeedHandler struct {
	repo           db.FeedQuerier
	nowPlayingRepo db.NowPlayingQuerier
	searcher       MovieSearcher
}

func NewFeedHandler(repo db.FeedQuerier, nowPlayingRepo db.NowPlayingQuerier, searcher MovieSearcher) *FeedHandler {
	return &FeedHandler{repo, nowPlayingRepo, searcher}
}

// splitSearch reads a leading filter such as "actor:" from a search. A query
// without a known filter is plain text, so a title containing a colon still
// searches as typed.
func splitSearch(searchQuery string) (filter string, query string) {
	before, after, ok := strings.Cut(searchQuery, ":")

	if !ok {
		return "", strings.TrimSpace(searchQuery)
	}

	filter = strings.ToLower(strings.TrimSpace(before))
	query = strings.TrimSpace(after)

	if filter == "dp" || filter == "dop" {
		filter = "cinematographer"
	}

	switch filter {
	case "movie", "actor", "cast", "director", "writer", "producer", "composer", "cinematographer", "editor", "rating":
		return filter, query
	}

	return "", strings.TrimSpace(searchQuery)
}

func (h *FeedHandler) GetFeed(c *fiber.Ctx) error {
	var movies types.Movies
	var persons types.Persons
	var nowPlaying types.Movies
	var tmdbResults []tmdb.SearchResult
	req := NewRequest(c)

	page := req.Page()
	lastHeader := c.Query("last-header", "0000-00-January")
	searchQuery := strings.TrimSpace(c.Query("search"))
	userID := req.UserID()
	searchQueryType := "movie"

	if searchQuery != "" {
		c.Set("HX-Push-Url", "/?search="+url.QueryEscape(searchQuery))

		filter, query := splitSearch(searchQuery)

		var err error

		switch filter {
		case "":
			searchQueryType = "all"

			movies, err = h.repo.SearchMovies(query)

			if err != nil {
				return err
			}

			persons, err = h.repo.SearchPersons(query, "")

			if err != nil {
				return err
			}

			// A movie missing from the diary can be added from TMDB, from the
			// results themselves. Adding needs a login, so signed out viewers
			// get the diary's matches only.
			if len(movies) == 0 && req.IsAuthenticated() && h.searcher != nil {
				result, searchErr := h.searcher.Search(query)

				if searchErr != nil {
					// Treat a failed search like one with no results
					slog.Error("failed to search TMDB", "query", query, "error", searchErr)
				} else {
					tmdbResults = result.Results
				}

				if len(tmdbResults) > 5 {
					tmdbResults = tmdbResults[:5]
				}
			}
		case "movie":
			movies, err = h.repo.SearchMovies(query)
		case "actor", "cast":
			persons, err = h.repo.SearchPersons(query, "cast")
			searchQueryType = "person"
		case "director", "writer", "producer", "composer", "cinematographer", "editor":
			persons, err = h.repo.SearchPersons(query, filter)
			searchQueryType = "person"
		case "rating":
			if rating, parseErr := ParseRating(query); parseErr == nil {
				movies, err = h.repo.SearchMoviesByRating(strconv.Itoa(rating), userID)
			}
		}

		if err != nil {
			return err
		}
	} else {
		var err error
		movies, err = h.repo.GetFeedMovies(userID, (page-1)*20)

		if err != nil {
			return err
		}

		c.Set("HX-Push-Url", "/")
	}

	var err error
	nowPlaying, err = h.nowPlayingRepo.GetNowPlaying(userID)

	if err != nil {
		slog.Error("[Now Playing]", "error", err)
		return err
	}

	// When there are no more movies to show, just return 200. Otherwise we
	// would display the "No movies seen" empty state which should only be
	// shown at the start.
	if len(movies) == 0 && page > 1 {
		return c.SendStatus(fiber.StatusOK)
	}

	// Group movies for display by year and month
	groupedMovies := make(map[string]types.Movies)

	for _, m := range movies {
		key := "TBD"

		if m.WatchedAt.Valid {
			// The feed dates Watches in the viewer's time zone. A search
			// lists release dates, which have none.
			if searchQuery == "" {
				m.WatchedAt.Time = m.WatchedAt.Time.In(req.TimeZone())
			}

			key = m.WatchedAt.Time.Format("2006-01-January")
		}

		if searchQuery != "" && m.ReleaseDate.Valid {
			key = m.ReleaseDate.Time.Format("2006-01-January")
		}

		groupedMovies[key] = append(groupedMovies[key], m)
	}

	// Grouping is not sorted. Get and sort the keys in descending order
	// and use the keys for presentation
	keys := make([]string, 0, len(groupedMovies))
	for k := range groupedMovies {
		keys = append(keys, k)
	}

	sort.Sort(sort.Reverse(sort.StringSlice(keys)))

	feed := views.Feed(views.FeedProps{
		LastHeader:    lastHeader,
		GroupedMovies: groupedMovies,
		SortedKeys:    keys,
		MovieCount:    len(movies),
		NextPage:      page + 1,
		NowPlaying:    nowPlaying,
		Persons:       persons,
		Query:         searchQuery,
		QueryType:     searchQueryType,
		TMDBSearch:    tmdbResults,
	})

	return Render(c, feed)
}
