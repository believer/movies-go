package handlers

import (
	"believer/movies/db"
	"believer/movies/types"
	"believer/movies/views"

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
	id, err := req.ParamIDString("id")
	if err != nil {
		return NotFound(c)
	}

	person, err := h.repo.GetPersonByID(id, req.UserID())
	if err != nil {
		return pageError(c, err)
	}

	awards, err := h.repo.GetAwards(id)
	if err != nil {
		return err
	}

	ownCompanies, err := h.repo.GetOwnCompanies(id, req.UserID())
	if err != nil {
		return err
	}

	totalCredits := len(person.Cast) + len(person.Director) + len(person.Writer) +
		len(person.Producer) + len(person.Composer) + len(person.Cinematographer) + len(person.Editor)

	return Render(c, views.Person(views.PersonProps{
		Awards:       types.GroupByCeremony(awards),
		OwnCompanies: ownCompanies,
		Person:       person,
		TotalCredits: totalCredits,
	}))
}
