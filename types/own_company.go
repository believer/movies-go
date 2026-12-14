package types

import (
	"believer/movies/slug"
	"strconv"
)

// Ownership is whether a person founded a production company, owns it, or
// both.
type Ownership struct {
	Founded bool `json:"founded" db:"founded"`
	Owned   bool `json:"owned" db:"owned"`
}

func (o Ownership) Relation() string {
	switch {
	case o.Founded && o.Owned:
		return "Founder and owner"
	case o.Founded:
		return "Founder"
	default:
		return "Owner"
	}
}

// OwnCompany is a production company a person founded or owns, with how
// many of its movies there are and the user has watched.
type OwnCompany struct {
	ID   int    `json:"id" db:"id"`
	Name string `json:"name" db:"name"`
	Ownership
	Movies int `json:"movies" db:"movies"`
	Seen   int `json:"seen" db:"seen"`
}

func (o OwnCompany) LinkTo() string {
	return slug.URL("production-company", o.Name, strconv.Itoa(o.ID))
}

// CompanyOwner is a person who founded or owns a production company.
type CompanyOwner struct {
	ID   int    `json:"id" db:"id"`
	Name string `json:"name" db:"name"`
	Ownership
}

func (o CompanyOwner) LinkTo() string {
	return personLink(o.Name, o.ID)
}
