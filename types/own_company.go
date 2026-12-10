package types

import (
	"believer/movies/slug"
	"fmt"
	"strconv"
)

// OwnCompany is a production company a person founded or owns, with how
// many of its movies there are and the user has watched.
type OwnCompany struct {
	ID      int    `json:"id" db:"id"`
	Name    string `json:"name" db:"name"`
	Founded bool   `json:"founded" db:"founded"`
	Owned   bool   `json:"owned" db:"owned"`
	Movies  int    `json:"movies" db:"movies"`
	Seen    int    `json:"seen" db:"seen"`
}

func (o OwnCompany) LinkTo() string {
	return slug.URL("production-company", o.Name, strconv.Itoa(o.ID))
}

func (o OwnCompany) Relation() string {
	return relation(o.Founded, o.Owned)
}

// CompanyOwner is a person who founded or owns a production company.
type CompanyOwner struct {
	ID      int    `json:"id" db:"id"`
	Name    string `json:"name" db:"name"`
	Founded bool   `json:"founded" db:"founded"`
	Owned   bool   `json:"owned" db:"owned"`
}

func (o CompanyOwner) LinkTo() string {
	return fmt.Sprintf("/person/%s-%d", slug.Make(o.Name), o.ID)
}

func (o CompanyOwner) Relation() string {
	return relation(o.Founded, o.Owned)
}

func relation(founded, owned bool) string {
	switch {
	case founded && owned:
		return "Founder and owner"
	case founded:
		return "Founder"
	default:
		return "Owner"
	}
}
