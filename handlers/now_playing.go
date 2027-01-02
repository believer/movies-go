package handlers

import (
	"believer/movies/db"
	"believer/movies/services/intake"
	"believer/movies/views"
	"strconv"

	"github.com/gofiber/fiber/v2"
)

type NowPlayingHandler struct {
	repo      db.NowPlayingQuerier
	movieRepo db.MovieQuerier
	intake    *intake.Intake
}

func NewNowPlayingHandler(repo db.NowPlayingQuerier, movieRepo db.MovieQuerier, intake *intake.Intake) *NowPlayingHandler {
	return &NowPlayingHandler{repo, movieRepo, intake}
}

func (h *NowPlayingHandler) GetNowPlaying(c *fiber.Ctx) error {
	req := NewRequest(c)
	nowPlaying, err := h.repo.GetNowPlaying(req.UserID())

	if err != nil {
		return err
	}

	return Render(c, views.NowPlaying(views.NowPlayingProps{
		Movies: nowPlaying,
	}))
}

func (h *NowPlayingHandler) GetManage(c *fiber.Ctx) error {
	req := NewRequest(c)
	if !req.IsAuthenticated() {
		return c.Redirect("/login")
	}

	nowPlaying, err := h.repo.GetNowPlaying(req.UserID())
	if err != nil {
		return err
	}

	return Render(c, views.NowPlayingManage(views.NowPlayingManageProps{
		Movies: nowPlaying,
	}))
}

func (h *NowPlayingHandler) PostManage(c *fiber.Ctx) error {
	req := NewRequest(c)
	userID := req.UserID()

	imdbID := req.FormValue("imdb_id")
	position, _ := strconv.ParseFloat(req.FormValue("position"), 64)

	imdbIDClean, err := ParseID(imdbID)
	if err != nil {
		return formError(c, fiber.StatusUnprocessableEntity, "#error", errUnusableID)
	}

	movieID, err := h.intake.EnsureMovie(intake.ByExternalID(imdbIDClean), intake.MovieOptions{})
	if err != nil {
		return err
	}

	err = h.movieRepo.UpdateNowPlaying(movieID, position, userID)
	if err != nil {
		return err
	}

	InvalidateStatsCache(userID)

	if req.IsHTMX() {
		return hxRedirect(c, "/now-playing/manage")
	}
	return c.Redirect("/now-playing/manage")
}

func (h *NowPlayingHandler) PutNowPlaying(c *fiber.Ctx) error {
	req := NewRequest(c)
	userID := req.UserID()

	movieID, err := req.ParamID("id")
	if err != nil {
		return err
	}

	position, err := strconv.ParseFloat(req.FormValue("position"), 64)
	if err != nil {
		return err
	}

	err = h.movieRepo.UpdateNowPlaying(movieID, position, userID)
	if err != nil {
		return err
	}

	InvalidateStatsCache(userID)

	movieObj, err := h.movieRepo.GetMovieByIDSimple(movieID)
	if err != nil {
		return err
	}
	movieObj.Position = position

	return Render(c, views.NowPlayingManageItem(movieObj))
}

func (h *NowPlayingHandler) DeleteNowPlaying(c *fiber.Ctx) error {
	req := NewRequest(c)
	userID := req.UserID()

	movieID, err := req.ParamID("id")
	if err != nil {
		return err
	}

	err = h.movieRepo.DeleteNowPlayingDirect(userID, movieID)
	if err != nil {
		return err
	}

	InvalidateStatsCache(userID)

	return c.SendString("")
}
