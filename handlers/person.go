package handlers

import (
	"believer/movies/db"
	"believer/movies/views"
	"database/sql"
	"errors"

	"github.com/gofiber/fiber/v2"
)

type PersonHandler struct {
	repo db.PersonQuerier
}

func NewPersonHandler(repo db.PersonQuerier) *PersonHandler {
	return &PersonHandler{repo}
}

func (h *PersonHandler) GetPersonByID(c *fiber.Ctx) error {
	req := NewRequest(c)
	id := req.IDString()
	person, err := h.repo.GetPersonByID(id, req.UserID())

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
	}

	academyAwards, academyWins, academyOrder, err := h.repo.GetGroupedAwards(id, db.AcademyAward)

	if err != nil {
		return err
	}

	baftas, baftaWins, baftaOrder, err := h.repo.GetGroupedAwards(id, db.Bafta)

	if err != nil {
		return err
	}

	ownCompanies, err := h.repo.GetOwnCompanies(id, req.UserID())

	if err != nil {
		return err
	}

	fields := []int{
		len(person.Cast),
		len(person.Director),
		len(person.Writer),
		len(person.Producer),
		len(person.Composer),
		len(person.Cinematographer),
		len(person.Editor),
	}

	totalCredits := 0
	for _, field := range fields {
		totalCredits += field
	}

	if req.IsJSON() {
		return c.JSON(map[string]any{
			"awards": map[string]any{
				"academyAwards": academyAwards,
				"baftas":        baftas,
			},
			"ownCompanies": ownCompanies,
			"person":       person,
		})
	}

	return Render(c, views.Person(views.PersonProps{
		AcademyAwards:      academyAwards,
		AcademyAwardsOrder: academyOrder,
		AcademyAwardsWon:   academyWins,
		Baftas:             baftas,
		BaftaOrder:         baftaOrder,
		BaftasWon:          baftaWins,
		OwnCompanies:       ownCompanies,
		Person:             person,
		TotalCredits:       totalCredits,
	}))
}
