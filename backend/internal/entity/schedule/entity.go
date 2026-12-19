package schedule

import "time"

type Ref struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Teacher struct {
	Ref
	Email      string `json:"email"`
	FirstName  string `json:"firstName"`
	LastName   string `json:"lastName"`
	MiddleName string `json:"middleName"`
}

type LessonInfo struct {
	Type        string `json:"type"`
	Format      string `json:"format"`
	Topic       string `json:"topic"`
	Room        string `json:"room"`
	Address     string `json:"address"`
	MeetingURL  string `json:"meetingUrl"`
	Description string `json:"description"`
}

type Lesson struct {
	ID         int64      `json:"id"`
	Discipline Ref        `json:"discipline"`
	Teacher    Teacher    `json:"teacher"`
	Groups     []Ref      `json:"groups"`
	StartsAt   time.Time  `json:"startsAt"`
	EndsAt     time.Time  `json:"endsAt"`
	Cancelled  bool       `json:"cancelled"`
	SeriesID   *int64     `json:"seriesId,omitempty"`
	PairNumber *int       `json:"pairNumber"`
	MovedFrom  *time.Time `json:"movedFrom,omitempty"`
	MovedUntil *time.Time `json:"movedUntil,omitempty"`
	LessonInfo
}

type Detail struct {
	Lesson
	Materials   []Material   `json:"materials"`
	Assignments []Assignment `json:"assignments"`
}

type Material struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	Description string `json:"description"`
}

type Assignment struct {
	ID          int64      `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	URL         string     `json:"url"`
	DueAt       *time.Time `json:"dueAt,omitempty"`
}

type ResourceInput struct {
	Title       string     `json:"title"`
	Description string     `json:"description"`
	URL         string     `json:"url"`
	DueAt       *time.Time `json:"dueAt,omitempty"`
}

type Week struct {
	WeekStart string   `json:"weekStart"`
	TimeZone  string   `json:"timeZone"`
	Lessons   []Lesson `json:"lessons"`
	Slots     []Slot   `json:"slots"`
}

type Slot struct {
	Number   int    `json:"number"`
	StartsAt string `json:"startsAt"`
	EndsAt   string `json:"endsAt"`
}

type SlotSettings struct {
	Slots []Slot `json:"slots"`
}

type Actor struct{ InstitutionID, UserID int64 }

type Create struct {
	RepeatWeekly bool      `json:"repeatWeekly,omitempty"`
	DisciplineID int64     `json:"disciplineId"`
	TeacherID    int64     `json:"teacherId"`
	GroupIDs     []int64   `json:"groupIds"`
	StartsAt     time.Time `json:"startsAt"`
	EndsAt       time.Time `json:"endsAt"`
	LessonInfo
}

type Change struct {
	Scope    string      `json:"scope,omitempty"`
	Action   string      `json:"action"`
	StartsAt *time.Time  `json:"startsAt,omitempty"`
	EndsAt   *time.Time  `json:"endsAt,omitempty"`
	Info     *LessonInfo `json:"info,omitempty"`
}
