package model

type FormField struct {
	Key      string `json:"key"`
	Label    string `json:"label"`
	Type     string `json:"type"` // text, number, date, file
	Required bool   `json:"required"`
}

type Room struct {
	ID                     int64       `json:"id"`
	OwnerID                int64       `json:"owner_id"`
	Name                   string      `json:"name"`
	Description            string      `json:"description"`
	Code                   string      `json:"code"`
	MaxMembers             int         `json:"max_members"`
	MaxActiveLoansPerMember int        `json:"max_active_loans_per_member"`
	LeaveMode              string      `json:"leave_mode"` // free, approval
	HasPhoto               bool        `json:"has_photo"`
	PhotoKey               string      `json:"-"`
	PhotoMime              string      `json:"-"`
	FormSchema             []FormField `json:"form_schema"`
	ActiveFormVersionID    int64       `json:"active_form_version_id,omitempty"`
	ActiveMemberCount      int         `json:"active_member_count,omitempty"`
	CreatedAt              string      `json:"created_at"`
}

type MembershipApplication struct {
	ID            int64  `json:"id"`
	RoomID        int64  `json:"room_id"`
	RoomName      string `json:"room_name,omitempty"`
	RoomCode      string `json:"room_code,omitempty"`
	BorrowerID    int64  `json:"borrower_id"`
	BorrowerEmail string `json:"borrower_email,omitempty"`
	BorrowerName  string `json:"borrower_name,omitempty"`
	Status        string `json:"status"`
	AnswersJSON   string `json:"answers_json"`
	ReviewNote    string `json:"review_note,omitempty"`
	CreatedAt     string `json:"created_at"`
}

type Membership struct {
	ID            int64  `json:"id"`
	RoomID        int64  `json:"room_id"`
	RoomName      string `json:"room_name,omitempty"`
	RoomCode      string `json:"room_code,omitempty"`
	LeaveMode     string `json:"leave_mode,omitempty"`
	BorrowerID    int64  `json:"borrower_id"`
	BorrowerEmail string `json:"borrower_email,omitempty"`
	BorrowerName  string `json:"borrower_name,omitempty"`
	Status        string `json:"status"`
	JoinedAt      string `json:"joined_at"`
}

type LeaveRequest struct {
	ID            int64  `json:"id"`
	MembershipID  int64  `json:"membership_id"`
	RoomID        int64  `json:"room_id"`
	RoomName      string `json:"room_name,omitempty"`
	BorrowerID    int64  `json:"borrower_id"`
	BorrowerEmail string `json:"borrower_email,omitempty"`
	Reason        string `json:"reason"`
	Status        string `json:"status"`
	CreatedAt     string `json:"created_at"`
}

type BorrowerDashboard struct {
	ActiveMemberships   []Membership            `json:"active_memberships"`
	PendingApplications []MembershipApplication `json:"pending_applications"`
	PendingLeaves       []LeaveRequest          `json:"pending_leaves"`
}

type ItemUnit struct {
	ID                 int64  `json:"id"`
	ItemID             int64  `json:"item_id"`
	UnitCode           string `json:"unit_code"`
	ConditionStatus    string `json:"condition_status"`
	AvailabilityStatus string `json:"availability_status"`
}

type Item struct {
	ID             int64      `json:"id"`
	RoomID         int64      `json:"room_id"`
	Name           string     `json:"name"`
	Code           string     `json:"code"`
	Description    string     `json:"description"`
	Status         string     `json:"status"`
	AvailableUnits int        `json:"available_units"`
	TotalUnits     int        `json:"total_units"`
	Units          []ItemUnit `json:"units,omitempty"`
}

type Loan struct {
	ID               int64  `json:"id"`
	RoomID           int64  `json:"room_id"`
	RoomName         string `json:"room_name,omitempty"`
	BorrowerID       int64  `json:"borrower_id"`
	BorrowerEmail    string `json:"borrower_email,omitempty"`
	ItemName         string `json:"item_name,omitempty"`
	UnitCode         string `json:"unit_code,omitempty"`
	Status           string `json:"status"`
	Purpose          string `json:"purpose"`
	RequestedStartAt string `json:"requested_start_at"`
	RequestedDueAt   string `json:"requested_due_at"`
	CreatedAt        string `json:"created_at"`
}
