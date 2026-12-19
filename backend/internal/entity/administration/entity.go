package administration

import (
	"errors"
	"time"

	account "github.com/letsssgooo/StudApp/internal/entity/account"
)

var (
	ErrForbidden         = errors.New("operation forbidden")
	ErrNotFound          = errors.New("object not found")
	ErrInvalid           = errors.New("invalid administration input")
	ErrConflict          = errors.New("object already exists")
	ErrActiveApplication = errors.New("active application exists")
	ErrLastAdministrator = errors.New("sole administrator cannot transfer")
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
	Name  string `json:"name,omitempty"`
	Roles []Role `json:"roles"`
}

type MemberSummary struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name  string `json:"name,omitempty"`
}

type MemberPage struct {
	Items     []MemberSummary `json:"items"`
	NextAfter string          `json:"nextAfter,omitempty"`
}

const (
	ApplicationPending           = "pending"
	ApplicationApproved          = "approved"
	ApplicationRejected          = "rejected"
	ApplicationWithdrawn         = "withdrawn"
	ApplicationJoin              = "join"
	ApplicationGroupChange       = "group_change"
	ApplicationInstitutionChange = "institution_change"
)

type ApplicationInput struct {
	Kind          string  `json:"kind,omitempty"`
	InstitutionID int64   `json:"institutionId"`
	Role          string  `json:"role"`
	GroupID       *int64  `json:"groupId,omitempty"`
	DisciplineIDs []int64 `json:"disciplineIds,omitempty"`
	Position      string  `json:"position,omitempty"`
	Comment       string  `json:"comment,omitempty"`
	SourceGroupID *int64  `json:"sourceGroupId,omitempty"`
	Version       int64   `json:"version,omitempty"`
}

type ApplicationReviewer struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

type Application struct {
	ID                int64                `json:"id"`
	Kind              string               `json:"kind"`
	Institution       account.Institution  `json:"institution"`
	Role              string               `json:"role"`
	Group             *Group               `json:"group,omitempty"`
	Disciplines       []Discipline         `json:"disciplines"`
	Position          string               `json:"position,omitempty"`
	Comment           string               `json:"comment,omitempty"`
	Status            string               `json:"status"`
	CreatedAt         time.Time            `json:"createdAt"`
	UpdatedAt         time.Time            `json:"updatedAt"`
	Version           int64                `json:"version"`
	SourceInstitution *account.Institution `json:"sourceInstitution,omitempty"`
	SourceGroup       *Group               `json:"sourceGroup,omitempty"`
	Applicant         account.User         `json:"applicant"`
	AssignedReviewer  *ApplicationReviewer `json:"assignedReviewer,omitempty"`
	ReviewedBy        *ApplicationReviewer `json:"reviewedBy,omitempty"`
	ReviewComment     string               `json:"reviewComment,omitempty"`
	ReviewedAt        *time.Time           `json:"reviewedAt,omitempty"`
	GroupRouted       bool                 `json:"groupRouted"`
}

type ApplicationPage struct {
	Items        []Application `json:"items"`
	NextAfter    *int64        `json:"nextAfter,omitempty"`
	PendingCount int           `json:"pendingCount"`
}

type ApplicationFilter struct {
	Status, Role, Query        string
	GroupID, ReviewerID, After int64
}

type ApplicationDecision struct {
	Status      string `json:"status"`
	Comment     string `json:"comment,omitempty"`
	Version     int64  `json:"version"`
	NameVersion int64  `json:"nameVersion"`
}

type ReviewerSelection struct {
	UserIDs []int64 `json:"userIds"`
}

type ReviewerPage struct {
	Selected []ApplicationReviewer `json:"selected"`
	Items    []ApplicationReviewer `json:"items"`
}
