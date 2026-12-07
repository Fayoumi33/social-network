package models

import "time"

type User struct {
	ID           string    `json:"id"`
	Email        string    `json:"email"`
	PasswordHash string    `json:"-"`
	FirstName    string    `json:"first_name"`
	LastName     string    `json:"last_name"`
	DOB          string    `json:"dob"`
	Nickname     string    `json:"nickname,omitempty"`
	AboutMe      string    `json:"about_me,omitempty"`
	AvatarPath   string    `json:"avatar_path,omitempty"`
	IsPublic     bool      `json:"is_public"`
	CreatedAt    time.Time `json:"created_at"`
}

type PublicUser struct {
	ID         string `json:"id"`
	Email      string `json:"email"`
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	Nickname   string `json:"nickname,omitempty"`
	AvatarPath string `json:"avatar_path,omitempty"`
}

type Session struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type Follower struct {
	ID          string    `json:"id"`
	FollowerID  string    `json:"follower_id"`
	FollowedID  string    `json:"followed_id"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	FollowerUser *PublicUser `json:"follower,omitempty"`
	FollowedUser *PublicUser `json:"followed,omitempty"`
}

type Post struct {
	ID           string      `json:"id"`
	UserID       string      `json:"user_id"`
	Content      string      `json:"content"`
	ImagePath    string      `json:"image_path,omitempty"`
	Privacy      string      `json:"privacy"`
	CreatedAt    time.Time   `json:"created_at"`
	Author       *PublicUser `json:"author,omitempty"`
	LikeCount    int         `json:"like_count"`
	DislikeCount int         `json:"dislike_count"`
	MyReaction   string      `json:"my_reaction,omitempty"`
	CommentCount int         `json:"comment_count"`
}

type Comment struct {
	ID           string      `json:"id"`
	PostID       string      `json:"post_id"`
	UserID       string      `json:"user_id"`
	ParentID     string      `json:"parent_id,omitempty"`
	Content      string      `json:"content"`
	ImagePath    string      `json:"image_path,omitempty"`
	CreatedAt    time.Time   `json:"created_at"`
	Author       *PublicUser `json:"author,omitempty"`
	LikeCount    int         `json:"like_count"`
	DislikeCount int         `json:"dislike_count"`
	MyReaction   string      `json:"my_reaction,omitempty"`
	Replies      []Comment   `json:"replies,omitempty"`
}

type Group struct {
	ID          string      `json:"id"`
	CreatorID   string      `json:"creator_id"`
	Title       string      `json:"title"`
	Description string      `json:"description"`
	ImagePath   string      `json:"image_path,omitempty"`
	CreatedAt   time.Time   `json:"created_at"`
	Creator     *PublicUser `json:"creator,omitempty"`
	IsMember         bool        `json:"is_member,omitempty"`
	MyRole           string      `json:"my_role,omitempty"`
	MemberCount      int         `json:"member_count,omitempty"`
	PendingInviteID  string      `json:"pending_invite_id,omitempty"`
}

type GroupMember struct {
	GroupID  string      `json:"group_id"`
	UserID   string      `json:"user_id"`
	Role     string      `json:"role"`
	JoinedAt time.Time   `json:"joined_at"`
	User     *PublicUser `json:"user,omitempty"`
}

type GroupInvitation struct {
	ID        string      `json:"id"`
	GroupID   string      `json:"group_id"`
	InviterID string      `json:"inviter_id"`
	InviteeID string      `json:"invitee_id"`
	Status    string      `json:"status"`
	CreatedAt time.Time   `json:"created_at"`
	Group     *Group      `json:"group,omitempty"`
	Inviter   *PublicUser `json:"inviter,omitempty"`
}

type GroupRequest struct {
	ID        string      `json:"id"`
	GroupID   string      `json:"group_id"`
	UserID    string      `json:"user_id"`
	Status    string      `json:"status"`
	CreatedAt time.Time   `json:"created_at"`
	Group     *Group      `json:"group,omitempty"`
	User      *PublicUser `json:"user,omitempty"`
}

type Event struct {
	ID          string    `json:"id"`
	GroupID     string    `json:"group_id"`
	CreatorID   string    `json:"creator_id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	EventTime   time.Time `json:"event_time"`
	CreatedAt   time.Time `json:"created_at"`
	Creator     *PublicUser `json:"creator,omitempty"`
	GoingCount  int       `json:"going_count,omitempty"`
	NotGoingCount int     `json:"not_going_count,omitempty"`
	MyResponse  string    `json:"my_response,omitempty"`
}

type EventResponse struct {
	EventID  string    `json:"event_id"`
	UserID   string    `json:"user_id"`
	Response string    `json:"response"`
	CreatedAt time.Time `json:"created_at"`
}

type Notification struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Type      string    `json:"type"`
	RelatedID string    `json:"related_id,omitempty"`
	Message   string    `json:"message"`
	IsRead    bool      `json:"is_read"`
	CreatedAt time.Time `json:"created_at"`
}

type Message struct {
	ID         string    `json:"id"`
	SenderID   string    `json:"sender_id"`
	ReceiverID string    `json:"receiver_id,omitempty"`
	GroupID    string    `json:"group_id,omitempty"`
	Content    string    `json:"content"`
	CreatedAt  time.Time `json:"created_at"`
	EditedAt   *time.Time `json:"edited_at,omitempty"`
	Sender     *PublicUser `json:"sender,omitempty"`
}
