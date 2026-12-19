package handlers

import (
	"believer/movies/db"
	"believer/movies/types"
	"believer/movies/views"
	"fmt"
	"strconv"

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
	awardType := req.Query("type")

	cfg, err := ceremonyFromQuery(c)

	if err != nil {
		return err
	}

	var movies types.Movies
	var name string

	if includeNominations {
		name = fmt.Sprintf(cfg.NominationName, numberOfAwards)
		movies, err = h.repo.GetByNominations(userID, numberOfAwards, awardType)
	} else {
		name = fmt.Sprintf(cfg.WinName, numberOfAwards)
		movies, err = h.repo.GetByWins(userID, numberOfAwards, awardType)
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
	yearNumber, err := req.ParamNumber("year")

	if err != nil {
		return NotFound(c)
	}

	year := strconv.Itoa(yearNumber)
	sort := req.QueryDefault("sort", "Movie")
	awardType := req.Query("type")

	_, err = ceremonyFromQuery(c)

	if err != nil {
		return err
	}

	switch sort {
	case "Movie":
		awards, err := h.repo.GetGroupedByMovie(year, awardType)

		if err != nil {
			return err
		}

		return Render(c, views.AwardsPage(views.AwardsPageProps{
			GroupedAwards: awards,
			Sort:          sort,
			Type:          awardType,
			Year:          year,
		}))
	case "Category":
		awards, err := h.repo.GetGroupedByCategory(year, awardType)

		if err != nil {
			return err
		}

		return Render(c, views.AwardsCategory(views.AwardsCategoryProps{
			Awards: awards,
			Sort:   sort,
			Type:   awardType,
			Year:   year,
		}))
	default:
		return fiber.NewError(fiber.StatusBadRequest, "Invalid sort value")
	}
}

func ceremonyFromQuery(c *fiber.Ctx) (types.Ceremony, error) {
	req := NewRequest(c)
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
