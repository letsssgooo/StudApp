package account

type User struct {
	ID    int64  `json:"id"`
	Email string `json:"email"`
}

type Institution struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type Membership struct {
	Institution Institution
	Roles       []string
}

type Session struct {
	User               User          `json:"user"`
	Institutions       []Institution `json:"institutions"`
	CurrentInstitution *Institution  `json:"currentInstitution"`
	Roles              []string      `json:"roles"`
}
