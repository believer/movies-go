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

	"github.com/a-h/templ"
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

type yearGraphSpec struct {
	query       func(userID, year string) ([]graph.GraphData, error)
	includeAll  bool
	title       func(year, currentYear string) string
	sectionHref func(year string) string
	barHref     string
	route       string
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

	now := time.Now()
	currentYear := now.Format("2006-01-02 15:04:05")

	props := views.StatsProps{
		Year: now.Format("2006"),
	}

	var (
		ratings             []graph.GraphData
		seenThisYearByMonth []graph.GraphData
		totals              []types.ListItem
		watchedByYear       []graph.GraphData
		watchedByWeekday    []graph.GraphData
		wilhelms            []int
		yearRatings         []graph.GraphData
		firstYear           int
	)

	// The queries are independent, so run them at once. Wait returns the
	// first error. Each goroutine writes to its own variable or distinct
	// props field, read only after g.Wait().
	var g errgroup.Group

	g.Go(func() (err error) { props.Reviews, err = h.repo.GetReviewsCount(userId); return })
	g.Go(func() (err error) { props.Stats, err = h.repo.GetStatsData(userId); return })
	g.Go(func() (err error) {
		props.MostWatchedCast, err = h.repo.GetMostWatchedByJob("cast", userId, "All")
		return
	})
	g.Go(func() (err error) { props.MostWatchedMovies, err = h.repo.GetMostWatchedMovies(userId); return })
	g.Go(func() (err error) { props.MoviesByYear, err = h.repo.GetMoviesByYear(userId, "All"); return })
	g.Go(func() (err error) {
		props.ShortestAndLongestMovie, err = h.repo.GetShortestAndLongestMovie(userId)
		return
	})
	g.Go(func() (err error) { props.AwardNominations, err = h.repo.GetMostAwardNominations(userId); return })
	g.Go(func() (err error) { props.AwardWins, err = h.repo.GetMostAwardWins(userId); return })
	g.Go(func() (err error) { props.MostAwardedMovies, err = h.repo.GetTopAwardedMovies(userId); return })

	g.Go(func() (err error) { ratings, err = h.repo.GetRatings(userId); return })
	g.Go(func() (err error) {
		seenThisYearByMonth, err = h.repo.GetWatchedThisYearByMonth(userId, currentYear)
		return
	})
	g.Go(func() (err error) { totals, err = h.repo.GetTotalWatchedByJobAndYear(userId, "cast", "All"); return })
	g.Go(func() (err error) { watchedByYear, err = h.repo.GetWatchedByYear(userId); return })
	g.Go(func() (err error) { watchedByWeekday, err = h.repo.GetWatchedByWeekday(userId, "All"); return })
	g.Go(func() (err error) { wilhelms, err = h.repo.GetWilhelmScreamCount(userId); return })
	g.Go(func() (err error) { yearRatings, err = h.repo.GetRatingsThisYear(userId, currentYear); return })
	g.Go(func() (err error) { firstYear, err = h.repo.FirstWatchYear(userId); return })

	if err := g.Wait(); err != nil {
		return err
	}

	props.BestYear = bestYearLabel(props.MoviesByYear)
	props.FormattedTotalRuntime = format.Runtime(props.Stats.TotalRuntime)
	props.Ratings = constructGraphFromData(ratings)
	props.SeenThisYear = constructGraphFromData(seenThisYearByMonth)
	props.TotalCast = format.Number(firstCount(totals))
	props.WatchedByYear = constructGraphFromData(watchedByYear)
	props.WatchedByWeekday = constructGraphFromData(watchedByWeekday)
	props.YearRatings = constructGraphFromData(yearRatings)
	props.Years = AvailableYears(now, firstYear)
	props.WilhelmScreams = wilhelms[0]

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

	return Render(c, views.MostWatchedPerson(views.MostWatchedPersonProps{
		Data:  persons,
		Job:   job,
		Title: cases.Title(language.English).String(job),
		Total: format.Number(firstCount(totals)),
		Year:  year,
		Years: years,
	}))
}

func (h *StatsHandler) GetHighestRankedPersonByJob(c *fiber.Ctx) error {
	req := NewRequest(c)
	job := req.QueryDefault("job", "cast")
	lowerJob := strings.ToLower(job)

	persons, err := h.repo.GetHighestRankedPersonByJob(req.UserID(), lowerJob)
	if err != nil {
		return err
	}

	return Render(c, views.HighestRating(views.HighestRatingProps{
		Data:  persons,
		Job:   job,
		Jobs:  []string{"Cast", "Composer", "Director", "Producer", "Writer"},
		Title: "Highest ranked " + lowerJob,
	}))
}

func constructGraphFromData(data []graph.GraphData) []graph.Bar {
	if len(data) == 0 {
		return nil
	}

	const (
		graphHeight = 200
		graphWidth  = 536
		charWidth   = 8.67
	)

	maxCount := slices.MaxFunc(data, func(a, b graph.GraphData) int {
		return cmp.Compare(a.Value, b.Value)
	}).Value

	elementsInGraph := graphWidth / len(data)
	barWidth := min(max(int(float64(graphWidth)/float64(len(data)))-5, 2), 100)
	bars := make([]graph.Bar, 0, len(data))

	// The data is used for a bar chart, so we need to convert the data
	for i, row := range data {
		// Subtract 46 from the graph height to make room for the labels
		barHeight := min(max(int(float64(row.Value)/float64(maxCount)*float64(graphHeight-46)), 2), graphHeight-46)
		// Space the bars evenly across the graph
		barX := elementsInGraph*i + 1
		barY := graphHeight - barHeight - 26

		// Position centered on the bar. Uses tabular nums so all digits are
		// the same width. A thousands separator counts as one too.
		centerX := float64(barX + barWidth/2)
		valueX := centerX - charWidth*float64(len(format.Number(row.Value)))/2
		labelX := centerX - charWidth*float64(len(row.Label))/2

		// Subtract 8 to put some space between the text and the bar
		valueY := barY - 8
		// 16.5 is the height of the text
		labelY := float64(barY) + float64(barHeight) + 20

		bars = append(bars, graph.Bar{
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

	return bars
}

func (h *StatsHandler) renderYearGraph(c *fiber.Ctx, spec yearGraphSpec) error {
	req := NewRequest(c)
	year := req.Query("year")
	currentYear := time.Now().Format("2006")
	yearTime, err := pgSelectedYear(year)
	if err != nil {
		return err
	}

	data, err := spec.query(req.UserID(), yearTime)
	if err != nil {
		return err
	}

	var years []string
	if spec.includeAll {
		years, err = req.YearsWithAll(h.repo)
	} else {
		years, err = req.Years(h.repo)
	}
	if err != nil {
		return err
	}

	sectionHref := ""
	if spec.sectionHref != nil {
		sectionHref = spec.sectionHref(year)
	}

	return Render(c, graph.WithYear(graph.WithYearProps{
		SectionHref: sectionHref,
		BarHref:     spec.barHref,
		Props: graph.Props{
			Bars:  constructGraphFromData(data),
			Title: spec.title(year, currentYear),
		},
		SelectedYear: year,
		Years:        years,
		Route:        spec.route,
	}))
}

func (h *StatsHandler) GetRatingsByYear(c *fiber.Ctx) error {
	return h.renderYearGraph(c, yearGraphSpec{
		query: h.repo.GetRatingsThisYear,
		title: func(year, currentYear string) string {
			if year == currentYear {
				return "Ratings this year"
			}
			return "Ratings " + year
		},
		sectionHref: func(year string) string { return "/stats/ratings/" + year },
		barHref:     "/rating",
		route:       "/stats/ratings",
	})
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
	return h.renderYearGraph(c, yearGraphSpec{
		query: h.repo.GetWatchedThisYearByMonth,
		title: func(year, currentYear string) string {
			if year == currentYear {
				return "Seen this year by month"
			}
			return "Seen " + year + " by month"
		},
		route: "/stats/by-month",
	})
}

func (h *StatsHandler) GetThisYearByWeekday(c *fiber.Ctx) error {
	return h.renderYearGraph(c, yearGraphSpec{
		query:      h.repo.GetWatchedByWeekday,
		includeAll: true,
		title: func(year, _ string) string {
			if year == "All" {
				return "Seen by weekday"
			}
			return "Seen " + year + " by weekday"
		},
		route: "/stats/by-weekday",
	})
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
	year := req.Year()

	items, err := h.repo.GetSeenWith(req.UserID(), year)
	if err != nil {
		return err
	}

	years, err := req.YearsWithAll(h.repo)
	if err != nil {
		return err
	}

	return Render(c, views.StatsSection(views.StatsSectionProps{
		Data:  items,
		Root:  "friend",
		Route: "/stats/seen-with",
		Title: "Seen with",
		Year:  year,
		Years: years,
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

	return Render(c, views.MoviesByYear(views.MoviesByYearProps{
		BestYear: bestYearLabel(moviesByYear),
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
	return renderUserStat(c, h.repo.GetStreaks, views.Streaks)
}

func (h *StatsHandler) GetActorDirectorPairs(c *fiber.Ctx) error {
	return renderUserStat(c, h.repo.GetActorDirectorPairs, views.ActorDirectorPairs)
}

func (h *StatsHandler) GetOwnProductions(c *fiber.Ctx) error {
	return renderUserStat(c, h.repo.GetOwnProductions, views.OwnProductions)
}

func (h *StatsHandler) GetMostWatchedSeries(c *fiber.Ctx) error {
	return renderUserStat(c, h.repo.GetMostWatchedSeries, views.MostWatchedSeries)
}

func renderUserStat[T any](
	c *fiber.Ctx,
	fetch func(string) (T, error),
	view func(T) templ.Component,
) error {
	data, err := fetch(NewRequest(c).UserID())
	if err != nil {
		return err
	}

	return Render(c, view(data))
}

func bestYearLabel(moviesByYear []graph.GraphData) string {
	bestYear := ""
	maxVal := 0

	for _, m := range moviesByYear {
		if m.Value > maxVal {
			maxVal = m.Value
			bestYear = m.Label
		}
	}

	return bestYear
}

func firstCount(items []types.ListItem) int {
	if len(items) == 0 {
		return 0
	}

	return items[0].Count
}
