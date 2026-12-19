package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"database/sql"
	"errors"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

type SeriesHandler struct {
	repo db.SeriesQuerier
}

func NewSeriesHandler(repo db.SeriesQuerier) *SeriesHandler {
	return &SeriesHandler{repo}
}

func (h *SeriesHandler) GetSeries(c *fiber.Ctx) error {
	req := NewRequest(c)
	paramID, err := req.ParamID("id")

	if err != nil {
		return NotFound(c)
	}

	id := strconv.Itoa(paramID)

	series, err := h.repo.GetSeriesByID(id)

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
	}

	movies, err := h.repo.GetSeriesMovies(id, req.UserID())

	if err != nil {
		return err
	}

	// Find the longest number in the series to set the correct
	// number of columns for the digits. Most times, a series doesn't
	// have more than one digit in the series, i.e., more than 9 movies.
	// But, there are cases, like MCU with more than 10 or Jackass with 2.5.
	totalMovies := 0
	longestNumber := 1

	for _, sm := range movies {
		totalMovies += len(sm.Movies)

		for _, m := range sm.Movies {
			// -1 only includes the decimal if it's larger than zero
			seriesNumber := len(strconv.FormatFloat(m.NumberInSeries, 'f', -1, 64))
			longestNumber = max(seriesNumber, longestNumber)
		}
	}

	return Render(c, views.Series(views.SeriesProps{
		LongestNumber: longestNumber,
		TotalMovies:   totalMovies,
		Movies:        movies,
		Series:        series,
	}))
}
