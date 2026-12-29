package handlers

import (
	"believer/movies/components/graph"
	"believer/movies/db"
	"believer/movies/format"
	"believer/movies/types"
	"believer/movies/views"
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/sync/errgroup"
	"golang.org/x/text/cases"
	"golang.org/x/text/language"
)

type StatsHandler struct {
	repo db.StatsQuerier
}

func NewStatsHandler(repo db.StatsQuerier) *StatsHandler {
	return &StatsHandler{repo}
}

// Handler for /stats.
func (h *StatsHandler) GetStats(c *fiber.Ctx) error {
	req := NewRequest(c)
	userId := req.UserID()

	// Check cache
	statsCacheMutex.RLock()
	cached, found := statsCache[userId]
	statsCacheMutex.RUnlock()

	if found && time.Since(cached.createdAt) < cacheTTL {
		return Render(c, views.Stats(cached.props))
	}

	var reviews int
	var stats types.Stats
	var cast []types.ListItem
	var movies []types.ListItem
	var moviesByYear []graph.GraphData
	var ratings []graph.GraphData
	var seenThisYearByMonth []graph.GraphData
	var shortestAndLongest types.Movies
	var totals []types.ListItem
	var watchedByYear []graph.GraphData
	var watchedByWeekday []graph.GraphData
	var wilhelms []int
	var yearRatings []graph.GraphData
	var awardNominations types.AwardPersonStat
	var awardWins types.AwardPersonStat
	var mostAwardedMovies []types.AwardMovieStat
	var firstYear int

	now := time.Now()
	year := now.Format("2006")
	currentYear := now.Format("2006-01-02 15:04:05")

	// The queries are independent, so run them at once. Wait returns the
	// first error.
	var g errgroup.Group

	g.Go(func() (err error) { reviews, err = h.repo.GetReviewsCount(userId); return })
	g.Go(func() (err error) { stats, err = h.repo.GetStatsData(userId); return })
	g.Go(func() (err error) { cast, err = h.repo.GetMostWatchedByJob("cast", userId, "All"); return })
	g.Go(func() (err error) { movies, err = h.repo.GetMostWatchedMovies(userId); return })
	g.Go(func() (err error) { moviesByYear, err = h.repo.GetMoviesByYear(userId, "All"); return })
	g.Go(func() (err error) { ratings, err = h.repo.GetRatings(userId); return })
	g.Go(func() (err error) {
		seenThisYearByMonth, err = h.repo.GetWatchedThisYearByMonth(userId, currentYear)
		return
	})
	g.Go(func() (err error) { shortestAndLongest, err = h.repo.GetShortestAndLongestMovie(userId); return })
	g.Go(func() (err error) { totals, err = h.repo.GetTotalWatchedByJobAndYear(userId, "cast", "All"); return })
	g.Go(func() (err error) { watchedByYear, err = h.repo.GetWatchedByYear(userId); return })
	g.Go(func() (err error) { watchedByWeekday, err = h.repo.GetWatchedByWeekday(userId, "All"); return })
	g.Go(func() (err error) { wilhelms, err = h.repo.GetWilhelmScreamCount(userId); return })
	g.Go(func() (err error) { yearRatings, err = h.repo.GetRatingsThisYear(userId, currentYear); return })
	g.Go(func() (err error) { awardNominations, err = h.repo.GetMostAwardNominations(userId); return })
	g.Go(func() (err error) { awardWins, err = h.repo.GetMostAwardWins(userId); return })
	g.Go(func() (err error) { mostAwardedMovies, err = h.repo.GetTopAwardedMovies(userId); return })
	g.Go(func() (err error) { firstYear, err = h.repo.FirstWatchYear(userId); return })

	if err := g.Wait(); err != nil {
		return err
	}

	totalCast := 0

	if len(totals) > 0 {
		totalCast = totals[0].Count
	}

	bestYear := ""
	maxYear := 0

	for _, m := range moviesByYear {
		if m.Value > maxYear {
			maxYear = m.Value
			bestYear = m.Label
		}
	}

	props := views.StatsProps{
		AwardNominations:        awardNominations,
		AwardWins:               awardWins,
		BestYear:                bestYear,
		FormattedTotalRuntime:   format.Runtime(stats.TotalRuntime),
		MostAwardedMovies:       mostAwardedMovies,
		MostWatchedCast:         cast,
		MostWatchedMovies:       movies,
		MoviesByYear:            moviesByYear,
		Ratings:                 constructGraphFromData(ratings),
		Reviews:                 reviews,
		SeenThisYear:            constructGraphFromData(seenThisYearByMonth),
		Stats:                   stats,
		TotalCast:               format.Number(totalCast),
		WatchedByYear:           constructGraphFromData(watchedByYear),
		WatchedByWeekday:        constructGraphFromData(watchedByWeekday),
		Year:                    year,
		YearRatings:             constructGraphFromData(yearRatings),
		Years:                   AvailableYears(now, firstYear),
		ShortestAndLongestMovie: shortestAndLongest,
		WilhelmScreams:          wilhelms[0],
	}

	// Cache the result
	statsCacheMutex.Lock()
	statsCache[userId] = cachedStats{
		props:     props,
		createdAt: time.Now(),
	}
	statsCacheMutex.Unlock()

	return Render(c, views.Stats(props))
}

func (h *StatsHandler) GetMostWatchedByJob(c *fiber.Ctx) error {
	req := NewRequest(c)
	job := req.Params("job")
	year := req.Year()
	userId := req.UserID()

	persons, err := h.repo.GetMostWatchedByJob(job, userId, year)
	if err != nil {
		return err
	}

	totals, err := h.repo.GetTotalWatchedByJobAndYear(userId, job, year)
	if err != nil {
		return err
	}

	years, err := req.YearsWithAll(h.repo)

	if err != nil {
		return err
	}

	totalJob := 0

	if len(totals) > 0 {
		totalJob = totals[0].Count
	}
	return Render(c, views.MostWatchedPerson(
		views.MostWatchedPersonProps{
			Data:  persons,
			Job:   job,
			Title: cases.Title(language.English).String(job),
			Total: format.Number(totalJob),
			Year:  year,
			Years: years,
		}))
}

func (h *StatsHandler) GetHighestRankedPersonByJob(c *fiber.Ctx) error {
	req := NewRequest(c)
	var persons []types.HighestRated

	job := req.QueryDefault("job", "cast")
	userId := req.UserID()
	title := "Highest ranked " + strings.ToLower(job)

	persons, err := h.repo.GetHighestRankedPersonByJob(userId, strings.ToLower(job))

	if err != nil {
		return err
	}

	jobs := []string{"Cast", "Composer", "Director", "Producer", "Writer"}

	return Render(c, views.HighestRating(
		views.HighestRatingProps{
			Data:  persons,
			Job:   job,
			Jobs:  jobs,
			Title: title,
		}))
}

func (h *StatsHandler) getGraphByYearWithQuery(userID string, year string, queryFunc func(string, string) ([]graph.GraphData, error)) ([]graph.Bar, error) {
	data, err := queryFunc(userID, year)

	if err != nil {
		return nil, err
	}

	return constructGraphFromData(data), nil
}

func constructGraphFromData(data []graph.GraphData) []graph.Bar {
	var graphData []graph.Bar

	graphHeight := 200
	graphWidth := 536
	maxCount := 0

	if len(data) > 0 {
		maxCount = slices.MaxFunc(data, func(a, b graph.GraphData) int {
			return cmp.Compare(a.Value, b.Value)
		}).Value
	}

	// The data is used for a bar chart, so we need to convert the data
	for i, row := range data {
		var (
			elementsInGraph = graphWidth / len(data)
			// Calcualte the bar Height
			// Subtract 46 from the graph height to make room for the labels
			barHeight = min(max(int(float64(row.Value)/float64(maxCount)*float64(graphHeight-46)), 2), graphHeight-46)
			barWidth  = min(max(int(float64(graphWidth)/float64(len(data)))-5, 2), 100)

			// Space the bars evenly across the graph
			barX = elementsInGraph*i + 1
			barY = graphHeight - barHeight - 26
		)

		// Position centered on the bar. Subtract 3.4 which is half the width of the text.
		// Uses tabular nums so all digits are the same width. A thousands
		// separator counts as one too.
		charWidth := 8.67
		numberOfCharsInCount := len(format.Number(row.Value))
		numberOfCharsInLabel := len(row.Label)

		halfWidthOfCount := charWidth * float64(numberOfCharsInCount) / 2
		halfWidthOfLabel := charWidth * float64(numberOfCharsInLabel) / 2

		valueX := float64(barX+(barWidth/2)) - halfWidthOfCount
		labelX := float64(barX+(barWidth/2)) - halfWidthOfLabel

		// Subtract 8 to put some space between the text and the bar
		valueY := barY - 8
		// 16,5 is the height of the text
		labelY := float64(barY) + float64(barHeight) + 20

		// Add the data to the graphData slice
		graphData = append(graphData, graph.Bar{
			Label:     row.Label,
			Value:     row.Value,
			BarHeight: barHeight,
			BarWidth:  barWidth,
			BarX:      barX,
			BarY:      barY,
			ValueX:    valueX,
			ValueY:    valueY,
			LabelX:    labelX,
			LabelY:    labelY,
		})
	}

	return graphData
}

func (h *StatsHandler) GetRatingsByYear(c *fiber.Ctx) error {
	req := NewRequest(c)
	userId := req.UserID()
	year := req.Query("year")
	currentYear := time.Now().Format("2006")
	yearTime, err := pgSelectedYear(year)

	if err != nil {
		return err
	}

	yearRatings, err := h.getGraphByYearWithQuery(userId, yearTime, h.repo.GetRatingsThisYear)

	if err != nil {
		return err
	}

	years, err := req.Years(h.repo)

	if err != nil {
		return err
	}

	title := "Ratings " + year

	if currentYear == year {
		title = "Ratings this year"
	}

	return Render(c, graph.WithYear(
		graph.WithYearProps{
			SectionHref: fmt.Sprintf("/stats/ratings/%s", year),
			BarHref:     "/rating",
			Props: graph.Props{
				Bars:  yearRatings,
				Title: title,
			},
			SelectedYear: year,
			Years:        years,
			Route:        "/stats/ratings",
		}))
}

func (h *StatsHandler) GetRatingsForYear(c *fiber.Ctx) error {
	req := NewRequest(c)
	userId := req.UserID()
	yearNumber, err := req.ParamNumber("year")

	if err != nil {
		return NotFound(c)
	}

	year := strconv.Itoa(yearNumber)
	movies, err := h.repo.GetRatingsForYear(year, userId)

	if err != nil {
		return err
	}

	sorted := make([]types.Movies, 10)

	for _, m := range movies {
		key := m.Rating.Int64 - 1
		sorted[key] = append(sorted[key], m)
	}

	slices.Reverse(sorted)

	return Render(c, views.Ratings(views.RatingsProps{
		Movies: sorted,
		Title:  fmt.Sprintf("Ratings in %s", year),
	}))
}

func (h *StatsHandler) GetThisYearByMonth(c *fiber.Ctx) error {
	req := NewRequest(c)
	userId := req.UserID()
	year := req.Query("year")
	currentYear := time.Now().Format("2006")
	yearTime, err := pgSelectedYear(year)

	if err != nil {
		return err
	}

	yearRatings, err := h.getGraphByYearWithQuery(userId, yearTime, h.repo.GetWatchedThisYearByMonth)

	if err != nil {
		return err
	}

	years, err := req.Years(h.repo)

	if err != nil {
		return err
	}

	title := "Seen " + year + " by month"

	if currentYear == year {
		title = "Seen this year by month"
	}

	return Render(c, graph.WithYear(
		graph.WithYearProps{
			Props: graph.Props{
				Bars:  yearRatings,
				Title: title,
			},
			SelectedYear: year,
			Years:        years,
			Route:        "/stats/by-month",
		}))
}

func (h *StatsHandler) GetThisYearByWeekday(c *fiber.Ctx) error {
	req := NewRequest(c)
	userId := req.UserID()
	year := req.Query("year")
	yearTime, err := pgSelectedYear(year)

	if err != nil {
		return err
	}

	yearRatings, err := h.getGraphByYearWithQuery(userId, yearTime, h.repo.GetWatchedByWeekday)

	if err != nil {
		return err
	}

	years, err := req.YearsWithAll(h.repo)

	if err != nil {
		return err
	}

	title := "Seen " + year + " by weekday"

	if year == "All" {
		title = "Seen by weekday"
	}

	return Render(c, graph.WithYear(
		graph.WithYearProps{
			Props: graph.Props{
				Bars:  yearRatings,
				Title: title,
			},
			SelectedYear: year,
			Years:        years,
			Route:        "/stats/by-weekday",
		}))
}

func pgSelectedYear(year string) (string, error) {
	if year == "All" {
		return "All", nil
	}

	parsedYear, err := strconv.Atoi(year)

	if err != nil {
		return "", err
	}

	return time.Date(parsedYear, time.September, 10, 0, 0, 0, 0, time.UTC).Format("2006-01-02 15:04:05"), nil
}

func (h *StatsHandler) GetBestOfTheYear(c *fiber.Ctx) error {
	req := NewRequest(c)
	userId := req.UserID()
	currentYear := time.Now().Format("2006")
	year := req.QueryDefault("year", currentYear)
	movies, err := h.repo.GetBestOfTheYear(userId, year)

	if err != nil {
		return err
	}

	years, err := req.Years(h.repo)

	if err != nil {
		return err
	}

	return Render(c, views.StatsSection(views.StatsSectionProps{
		Data:  movies,
		Title: "Best of the year",
		Route: "/stats/best-of-the-year",
		Root:  "movie",
		Year:  year,
		Years: years,
	}))
}

func (h *StatsHandler) GetWilhelmScream(c *fiber.Ctx) error {
	req := NewRequest(c)
	userId := req.UserID()

	movies, err := h.repo.GetWilhelmMovies(userId, req.Offset())

	if err != nil {
		return err
	}

	return renderPage(c, len(movies), views.ListView(views.ListViewProps{
		EmptyState: "No movies with the Wilhelm scream",
		Name:       "Wilhelm screams",
		NextPage:   nextPage(req, "/stats/wilhelm-scream", len(movies)),
		Movies:     movies,
	}))
}

func (h *StatsHandler) GetSeenWith(c *fiber.Ctx) error {
	req := NewRequest(c)
	items, err := h.repo.GetSeenWith(req.UserID())

	if err != nil {
		return err
	}

	// A linked Friend links to their Profile, which needs a login
	root := ""

	if req.IsAuthenticated() {
		root = "friend"
	}

	return Render(c, views.StatsSection(views.StatsSectionProps{
		Data:  items,
		Root:  root,
		Title: "Seen with",
	}))
}

func (h *StatsHandler) GetMoviesByYearStat(c *fiber.Ctx) error {
	req := NewRequest(c)
	userId := req.UserID()
	year := req.Year()

	moviesByYear, err := h.repo.GetMoviesByYear(userId, year)

	if err != nil {
		return err
	}

	years, err := req.YearsWithAll(h.repo)

	if err != nil {
		return err
	}

	bestYear := ""
	maxYear := 0

	for _, m := range moviesByYear {
		if m.Value > maxYear {
			maxYear = m.Value
			bestYear = m.Label
		}
	}

	return Render(c, views.MoviesByYear(views.MoviesByYearProps{
		BestYear: bestYear,
		Movies:   moviesByYear,
		Year:     year,
		Years:    years,
	}))
}

func (h *StatsHandler) GetHotTakes(c *fiber.Ctx) error {
	userId := NewRequest(c).UserID()

	takes, err := h.repo.GetHotTakes(userId)

	if err != nil {
		return err
	}

	comparison, err := h.repo.GetIMDbComparison(userId)

	if err != nil {
		return err
	}

	return Render(c, views.HotTakes(views.HotTakesProps{
		Takes:      takes,
		Comparison: comparison,
	}))
}

func (h *StatsHandler) GetStreaks(c *fiber.Ctx) error {
	streaks, err := h.repo.GetStreaks(NewRequest(c).UserID())

	if err != nil {
		return err
	}

	return Render(c, views.Streaks(streaks))
}

func (h *StatsHandler) GetActorDirectorPairs(c *fiber.Ctx) error {
	pairs, err := h.repo.GetActorDirectorPairs(NewRequest(c).UserID())

	if err != nil {
		return err
	}

	return Render(c, views.ActorDirectorPairs(pairs))
}

func (h *StatsHandler) GetOwnProductions(c *fiber.Ctx) error {
	items, err := h.repo.GetOwnProductions(NewRequest(c).UserID())

	if err != nil {
		return err
	}

	return Render(c, views.OwnProductions(items))
}

func (h *StatsHandler) GetMostWatchedSeries(c *fiber.Ctx) error {
	series, err := h.repo.GetMostWatchedSeries(NewRequest(c).UserID())

	if err != nil {
		return err
	}

	return Render(c, views.MostWatchedSeries(series))
}
