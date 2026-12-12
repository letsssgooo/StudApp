package administration

import "errors"

var (
	ErrForbidden = errors.New("operation forbidden")
	ErrNotFound  = errors.New("object not found")
	ErrInvalid   = errors.New("invalid administration input")
	ErrConflict  = errors.New("object already exists")
)

const (
	Admin     = "admin"
	Teacher   = "teacher"
	Assistant = "assistant"
	Student   = "student"
)

type Actor struct {
	UserID, InstitutionID int64
}

type Group struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type Discipline struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Role struct {
	Name         string `json:"name"`
	GroupID      *int64 `json:"groupId,omitempty"`
	DisciplineID *int64 `json:"disciplineId,omitempty"`
}

func (r Role) Valid() bool {
	switch r.Name {
	case Admin:
		return r.GroupID == nil && r.DisciplineID == nil
	case Teacher, Assistant:
		return r.GroupID == nil && r.DisciplineID != nil && *r.DisciplineID > 0
	case Student:
		return r.DisciplineID == nil && (r.GroupID == nil || *r.GroupID > 0)
	}
	return false
}

type Member struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Roles []Role `json:"roles"`
}

type MemberSummary struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type MemberPage struct {
	Items     []MemberSummary `json:"items"`
	NextAfter string          `json:"nextAfter,omitempty"`
}
