package handlers

import (
	"believer/movies/db"
	"believer/movies/types"
	"believer/movies/views"
	"database/sql"
	"errors"
	"strconv"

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
	paramID, err := req.ParamID("id")

	if err != nil {
		return NotFound(c)
	}

	id := strconv.Itoa(paramID)
	person, err := h.repo.GetPersonByID(id, req.UserID())

	if errors.Is(err, sql.ErrNoRows) {
		return NotFound(c)
	}

	if err != nil {
		return err
	}

	awards, err := h.repo.GetAwards(id)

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

	return Render(c, views.Person(views.PersonProps{
		Awards:       types.GroupByCeremony(awards),
		OwnCompanies: ownCompanies,
		Person:       person,
		TotalCredits: totalCredits,
	}))
}
