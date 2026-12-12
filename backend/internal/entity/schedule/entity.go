package schedule

import "time"

type Ref struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Lesson struct {
	ID         int64     `json:"id"`
	Discipline Ref       `json:"discipline"`
	Teacher    Ref       `json:"teacher"`
	Groups     []Ref     `json:"groups"`
	StartsAt   time.Time `json:"startsAt"`
	EndsAt     time.Time `json:"endsAt"`
	Cancelled  bool      `json:"cancelled"`
}

type Detail struct {
	Lesson
	Materials   []Ref `json:"materials"`
	Assignments []Ref `json:"assignments"`
}

type Week struct {
	WeekStart string   `json:"weekStart"`
	TimeZone  string   `json:"timeZone"`
	Lessons   []Lesson `json:"lessons"`
}

type Actor struct{ InstitutionID, UserID int64 }

type Create struct {
	DisciplineID int64     `json:"disciplineId"`
	TeacherID    int64     `json:"teacherId"`
	GroupIDs     []int64   `json:"groupIds"`
	StartsAt     time.Time `json:"startsAt"`
	EndsAt       time.Time `json:"endsAt"`
}

type Change struct {
	Action   string     `json:"action"`
	StartsAt *time.Time `json:"startsAt,omitempty"`
	EndsAt   *time.Time `json:"endsAt,omitempty"`
}
