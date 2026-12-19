package account

type Name struct {
	FirstName  string `json:"firstName,omitempty"`
	LastName   string `json:"lastName,omitempty"`
	MiddleName string `json:"middleName,omitempty"`
}

type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
	Name
	NameVersion int64 `json:"nameVersion"`
}

type Institution struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Membership struct {
	Institution           Institution
	Roles                 []string
	Groups                []string
	StudyGroups           []Institution
	CanReviewApplications bool
}

type Session struct {
	User                  User          `json:"user"`
	Institutions          []Institution `json:"institutions"`
	CurrentInstitution    *Institution  `json:"currentInstitution"`
	Roles                 []string      `json:"roles"`
	Groups                []string      `json:"groups"`
	StudyGroups           []Institution `json:"studyGroups"`
	CanReviewApplications bool          `json:"canReviewApplications"`
}
