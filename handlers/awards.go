package handlers

import (
	"believer/movies/db"
	"believer/movies/types"
	"believer/movies/views"
	"fmt"

	"github.com/gofiber/fiber/v2"
)

type AwardsHandler struct {
	repo db.AwardsQuerier
}

func NewAwardsHandler(repo db.AwardsQuerier) *AwardsHandler {
	return &AwardsHandler{repo}
}

func (h *AwardsHandler) GetMoviesByNumberOfAwards(c *fiber.Ctx) error {
	req := NewRequest(c)
	userID := req.UserID()
	numberOfAwards, err := req.ParamNumber("awards")
	if err != nil {
		return NotFound(c)
	}

	includeNominations := req.QueryBool("nominations")
	cfg, err := ceremonyFromQuery(req)
	if err != nil {
		return err
	}

	var movies types.Movies
	var name string

	if includeNominations {
		name = fmt.Sprintf(cfg.NominationName, numberOfAwards)
		movies, err = h.repo.GetByNominations(userID, numberOfAwards, cfg.Type)
	} else {
		name = fmt.Sprintf(cfg.WinName, numberOfAwards)
		movies, err = h.repo.GetByWins(userID, numberOfAwards, cfg.Type)
	}

	if err != nil {
		return err
	}

	return Render(c, views.ListView(views.ListViewProps{
		EmptyState: cfg.EmptyState,
		Name:       name,
		Movies:     movies,
	}))
}

func (h *AwardsHandler) GetAwardsByYear(c *fiber.Ctx) error {
	req := NewRequest(c)
	year, err := req.ParamNumberString("year")
	if err != nil {
		return NotFound(c)
	}

	sort := req.QueryDefault("sort", "Movie")
	ceremony, err := ceremonyFromQuery(req)
	if err != nil {
		return err
	}

	switch sort {
	case "Movie":
		awards, err := h.repo.GetGroupedByMovie(year, ceremony.Type)

		if err != nil {
			return err
		}

		return Render(c, views.AwardsPage(views.AwardsPageProps{
			Ceremony:      ceremony,
			GroupedAwards: awards,
			Sort:          sort,
			Year:          year,
		}))
	case "Category":
		awards, err := h.repo.GetGroupedByCategory(year, ceremony.Type)

		if err != nil {
			return err
		}

		return Render(c, views.AwardsCategory(views.AwardsCategoryProps{
			Awards:   awards,
			Ceremony: ceremony,
			Sort:     sort,
			Year:     year,
		}))
	default:
		return fiber.NewError(fiber.StatusBadRequest, "Invalid sort value")
	}
}

func ceremonyFromQuery(req Request) (types.Ceremony, error) {
	awardType := req.Query("type")

	if awardType == "" {
		return types.Ceremony{}, fiber.NewError(fiber.StatusBadRequest, "Missing awardType")
	}

	cfg, ok := types.GetCeremony(awardType)
	if !ok {
		return types.Ceremony{}, fiber.NewError(fiber.StatusBadRequest, "Incompatible awardType")
	}

	return cfg, nil
}
