package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"database/sql"
	"errors"
	"fmt"
	"html"
	"strconv"
	"strings"

	"github.com/gofiber/fiber/v2"
)

type AdminSeriesHandler struct {
	repo db.SeriesQuerier
}

func NewAdminSeriesHandler(repo db.SeriesQuerier) *AdminSeriesHandler {
	return &AdminSeriesHandler{repo}
}

// AdminSeriesRoutes adds the series routes to the admin group, so the router
// and the tests share them.
func AdminSeriesRoutes(r fiber.Router, h *AdminSeriesHandler) {
	r.Get("/series", h.SearchSeries)
	r.Post("/series", h.CreateSeries)
	r.Get("/series/names", h.GetSeriesNames)
	r.Get("/series/:id", h.GetSeries)
	r.Put("/series/:id", h.RenameSeries)
	r.Delete("/series/:id", h.DeleteSeries)
	r.Post("/series/:id/parents", h.AddParent)
	r.Delete("/series/:id/parents/:parentId", h.RemoveParent)
	r.Get("/series/:id/movies", h.SearchMovies)
	r.Post("/series/:id/movies", h.AddMovies)
	r.Put("/series/:id/movies/:movieId", h.SetMovieNumber)
	r.Delete("/series/:id/movies/:movieId", h.RemoveMovie)
}

// formError answers a form with a message for its error element, target.
// htmx swaps error responses too, so the status can say what went wrong.
func formError(c *fiber.Ctx, status int, target string, message string) error {
	c.Set("HX-Retarget", target)
	c.Set("HX-Reswap", "innerHTML")
	c.Set("Content-Type", "text/html")

	return c.Status(status).SendString(html.EscapeString(message))
}

// seriesError answers a form with the message for a series write error, or
// returns the error when it has none. name is the series the form names: the
// new name, or the parent being added.
func seriesError(c *fiber.Ctx, target string, name string, err error) error {
	switch {
	case errors.Is(err, db.ErrSeriesNameTaken):
		return formError(c, fiber.StatusConflict, target, fmt.Sprintf("A series named %s already exists", name))
	case errors.Is(err, db.ErrSeriesLoop):
		return formError(c, fiber.StatusUnprocessableEntity, target, fmt.Sprintf("%s is this series or one of its child series", name))
	case errors.Is(err, db.ErrAlreadyInSeries):
		return formError(c, fiber.StatusConflict, target, "A movie is already in the series. Change its number instead.")
	case errors.Is(err, db.ErrSeriesNotEmpty):
		return formError(c, fiber.StatusConflict, target, "Only a series without movies, parents or child series can be deleted")
	case errors.Is(err, sql.ErrNoRows):
		return c.SendStatus(fiber.StatusNotFound)
	}

	return err
}

func formNumber(c *fiber.Ctx, key string) (float64, bool) {
	n, err := strconv.ParseFloat(strings.TrimSpace(c.FormValue(key)), 64)
	return n, err == nil
}

func (h *AdminSeriesHandler) SearchSeries(c *fiber.Ctx) error {
	series, err := h.repo.SearchSeries(c.Query("series"))

	if err != nil {
		return err
	}

	return Render(c, views.AdminSeriesSearchResults(series))
}

func (h *AdminSeriesHandler) GetSeriesNames(c *fiber.Ctx) error {
	names, err := h.repo.GetSeriesNames()

	if err != nil {
		return err
	}

	return Render(c, views.AdminSeriesNames(names))
}

func (h *AdminSeriesHandler) CreateSeries(c *fiber.Ctx) error {
	const target = "#admin-series-create-error"

	name := strings.TrimSpace(c.FormValue("name"))

	if name == "" {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Name the series")
	}

	parent := strings.TrimSpace(c.FormValue("parent"))
	id, err := h.repo.CreateSeries(name, parent)

	if errors.Is(err, db.ErrSeriesLoop) {
		return seriesError(c, target, parent, err)
	}

	if err != nil {
		return seriesError(c, target, name, err)
	}

	c.Set("HX-Redirect", fmt.Sprintf("/admin/series/%d", id))

	return c.SendStatus(fiber.StatusOK)
}

func (h *AdminSeriesHandler) GetSeries(c *fiber.Ctx) error {
	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	series, err := h.repo.GetAdminSeries(id)

	if errors.Is(err, sql.ErrNoRows) {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err != nil {
		return err
	}

	return Render(c, views.AdminSeries(series))
}

// renderManage answers a change with the series' manage section, read
// again.
func (h *AdminSeriesHandler) renderManage(c *fiber.Ctx, id int) error {
	series, err := h.repo.GetAdminSeries(id)

	if errors.Is(err, sql.ErrNoRows) {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err != nil {
		return err
	}

	return Render(c, views.AdminSeriesManage(series))
}

func (h *AdminSeriesHandler) RenameSeries(c *fiber.Ctx) error {
	const target = "#admin-series-name-error"

	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	name := strings.TrimSpace(c.FormValue("name"))

	if name == "" {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Name the series")
	}

	if err := h.repo.RenameSeries(id, name); err != nil {
		return seriesError(c, target, name, err)
	}

	// The name is the page's title too, so the whole page reloads
	c.Set("HX-Refresh", "true")

	return c.SendStatus(fiber.StatusOK)
}

func (h *AdminSeriesHandler) DeleteSeries(c *fiber.Ctx) error {
	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err := h.repo.DeleteSeries(id); err != nil {
		return seriesError(c, "#admin-series-delete-error", "", err)
	}

	c.Set("HX-Redirect", "/admin")

	return c.SendStatus(fiber.StatusOK)
}

func (h *AdminSeriesHandler) AddParent(c *fiber.Ctx) error {
	const target = "#admin-series-parent-error"

	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	parent := strings.TrimSpace(c.FormValue("parent"))

	if parent == "" {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Name the parent series")
	}

	if err := h.repo.AddSeriesParent(id, parent); err != nil {
		return seriesError(c, target, parent, err)
	}

	return h.renderManage(c, id)
}

func (h *AdminSeriesHandler) RemoveParent(c *fiber.Ctx) error {
	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	parentID, err := NewRequest(c).ParamID("parentId")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err := h.repo.RemoveSeriesParent(id, parentID); err != nil {
		return err
	}

	return h.renderManage(c, id)
}

func (h *AdminSeriesHandler) SearchMovies(c *fiber.Ctx) error {
	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	movies, err := h.repo.SearchMoviesToAdd(id, c.Query("search"))

	if err != nil {
		return err
	}

	return Render(c, views.AdminSeriesMovieResults(id, movies))
}

// AddMovies adds the movies given a number, from pairs of movie_id and
// number fields. Movies left without a number aren't added.
func (h *AdminSeriesHandler) AddMovies(c *fiber.Ctx) error {
	const target = "#admin-series-movie-error"

	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	args := c.Request().PostArgs()
	movieIDs := args.PeekMulti("movie_id")
	numbers := args.PeekMulti("number")

	if len(movieIDs) != len(numbers) {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Pick a movie to add")
	}

	var movies []db.MovieNumber

	for i, value := range numbers {
		value := strings.TrimSpace(string(value))

		if value == "" {
			continue
		}

		movieID, err := strconv.Atoi(string(movieIDs[i]))

		if err != nil {
			return formError(c, fiber.StatusUnprocessableEntity, target, "Pick a movie to add")
		}

		number, err := strconv.ParseFloat(value, 64)

		if err != nil {
			return formError(c, fiber.StatusUnprocessableEntity, target, "Give the movies to add a number in the series")
		}

		movies = append(movies, db.MovieNumber{MovieID: movieID, Number: number})
	}

	if len(movies) == 0 {
		return formError(c, fiber.StatusUnprocessableEntity, target, "Give the movies to add a number in the series")
	}

	if err := h.repo.AddMoviesToSeries(id, movies); err != nil {
		return seriesError(c, target, "", err)
	}

	return h.renderManage(c, id)
}

func (h *AdminSeriesHandler) SetMovieNumber(c *fiber.Ctx) error {
	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	movieID, err := NewRequest(c).ParamID("movieId")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	number, ok := formNumber(c, "number")

	if !ok {
		return formError(c, fiber.StatusUnprocessableEntity, "#admin-series-movies-error", "Give the movie a number in the series")
	}

	if err := h.repo.SetMovieNumber(id, movieID, number); err != nil {
		return seriesError(c, "#admin-series-movies-error", "", err)
	}

	return h.renderManage(c, id)
}

func (h *AdminSeriesHandler) RemoveMovie(c *fiber.Ctx) error {
	id, err := NewRequest(c).ParamID("id")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	movieID, err := NewRequest(c).ParamID("movieId")

	if err != nil {
		return c.SendStatus(fiber.StatusNotFound)
	}

	if err := h.repo.RemoveMovieFromSeries(id, movieID); err != nil {
		return err
	}

	return h.renderManage(c, id)
}
