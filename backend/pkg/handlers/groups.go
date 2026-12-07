package handlers

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"backend/pkg/models"
	"backend/pkg/utils"
)

func CreateGroup(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		if err := r.ParseMultipartForm(10 << 20); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid form data")
			return
		}

		title := strings.TrimSpace(r.FormValue("title"))
		description := strings.TrimSpace(r.FormValue("description"))

		if title == "" {
			utils.JSONError(w, http.StatusBadRequest, "group title is required")
			return
		}
		if len(title) < 3 {
			utils.JSONError(w, http.StatusBadRequest, "group title must be at least 3 characters")
			return
		}
		if len(title) > 100 {
			utils.JSONError(w, http.StatusBadRequest, "group title must be 100 characters or less")
			return
		}
		if len(description) > 500 {
			utils.JSONError(w, http.StatusBadRequest, "group description must be 500 characters or less")
			return
		}

		imagePath, _ := saveUploadedImage(r, "image")

		id := utils.GenerateID()
		var createdAt time.Time
		err := db.QueryRow(`INSERT INTO groups (id, creator_id, title, description, image_path) VALUES (?, ?, ?, ?, ?) RETURNING created_at`, id, current.ID, title, description, imagePath).Scan(&createdAt)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to create group")
			return
		}
		_, _ = db.Exec(`INSERT INTO group_members (group_id, user_id, role) VALUES (?, ?, 'admin')`, id, current.ID)

		utils.JSONResponse(w, http.StatusCreated, models.Group{ID: id, CreatorID: current.ID, Title: title, Description: description, ImagePath: imagePath, CreatedAt: createdAt})
	}
}

func ListGroups(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)

		rows, err := db.Query(`
			SELECT g.id, g.creator_id, g.title, g.description, g.image_path, g.created_at,
			       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM groups g
			JOIN users u ON u.id = g.creator_id
			ORDER BY g.created_at DESC
		`)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to list groups")
			return
		}
		defer rows.Close()

		groups := []models.Group{}
		for rows.Next() {
			var g models.Group
			var u models.PublicUser
			var nickname, avatarPath, groupImage sql.NullString
			_ = rows.Scan(&g.ID, &g.CreatorID, &g.Title, &g.Description, &groupImage, &g.CreatedAt,
				&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			g.ImagePath = groupImage.String
			u.ID = g.CreatorID
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			g.Creator = &u
			_ = db.QueryRow(`SELECT COUNT(*) FROM group_members WHERE group_id = ?`, g.ID).Scan(&g.MemberCount)
			if current != nil {
				g.IsMember = isGroupMember(db, g.ID, current.ID)
				if !g.IsMember {
					var invID string
					err := db.QueryRow(`SELECT id FROM group_invitations WHERE group_id = ? AND invitee_id = ? AND status = 'pending'`, g.ID, current.ID).Scan(&invID)
					if err == nil {
						g.PendingInviteID = invID
					}
				}
			}
			groups = append(groups, g)
		}

		utils.JSONResponse(w, http.StatusOK, groups)
	}
}

func GetGroup(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := utils.SlugID(r, "/api/groups/")
		if id == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}

		g, err := fetchGroup(db, id)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "group not found")
			return
		}

		current := getCurrentUser(r)
		if current != nil {
			g.IsMember = isGroupMember(db, g.ID, current.ID)
			if g.IsMember {
				var role string
				_ = db.QueryRow(`SELECT role FROM group_members WHERE group_id = ? AND user_id = ?`, g.ID, current.ID).Scan(&role)
				g.MyRole = role
			} else {
				var invID string
				err = db.QueryRow(`SELECT id FROM group_invitations WHERE group_id = ? AND invitee_id = ? AND status = 'pending'`, g.ID, current.ID).Scan(&invID)
				if err == nil {
					g.PendingInviteID = invID
				}
			}
		}

		utils.JSONResponse(w, http.StatusOK, g)
	}
}

func InviteToGroup(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		groupID := utils.SlugID(r, "/api/groups/")
		if groupID == "" || !isGroupMember(db, groupID, current.ID) {
			utils.JSONError(w, http.StatusForbidden, "not a member")
			return
		}

		var req struct {
			UserID string `json:"user_id"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		userID := strings.TrimSpace(req.UserID)
		if userID == "" {
			utils.JSONError(w, http.StatusBadRequest, "user ID is required")
			return
		}
		if userID == current.ID {
			utils.JSONError(w, http.StatusBadRequest, "you cannot invite yourself")
			return
		}

		var exists bool
		_ = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM users WHERE id = ?)`, userID).Scan(&exists)
		if !exists {
			utils.JSONError(w, http.StatusNotFound, "user not found")
			return
		}

		if isGroupMember(db, groupID, userID) {
			utils.JSONError(w, http.StatusConflict, "user is already a member")
			return
		}

		var existingID string
		err := db.QueryRow(`SELECT id FROM group_invitations WHERE group_id = ? AND invitee_id = ? AND status = 'pending'`, groupID, userID).Scan(&existingID)
		if err == nil {
			utils.JSONError(w, http.StatusConflict, "invitation already sent")
			return
		}

		_, _ = db.Exec(`DELETE FROM group_invitations WHERE group_id = ? AND invitee_id = ?`, groupID, userID)

		id := utils.GenerateID()
		_, err = db.Exec(`INSERT INTO group_invitations (id, group_id, inviter_id, invitee_id) VALUES (?, ?, ?, ?)`, id, groupID, current.ID, userID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to invite")
			return
		}

		g, _ := fetchGroup(db, groupID)
		var alreadyNotified bool
		_ = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM notifications WHERE user_id = ? AND type = 'group_invitation' AND message LIKE '%' || ? || '%' AND is_read = 0)`, userID, g.Title).Scan(&alreadyNotified)
		if !alreadyNotified {
			createNotification(db, userID, "group_invitation", id, "You have been invited to join "+g.Title)
		}
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "invitation sent"})
	}
}

func JoinGroup(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		groupID := utils.SlugID(r, "/api/groups/")
		if groupID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}

		var exists bool
		_ = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM groups WHERE id = ?)`, groupID).Scan(&exists)
		if !exists {
			utils.JSONError(w, http.StatusNotFound, "group not found")
			return
		}

		if isGroupMember(db, groupID, current.ID) {
			utils.JSONError(w, http.StatusConflict, "already a member")
			return
		}

		id := utils.GenerateID()
		_, err := db.Exec(`
			INSERT INTO group_requests (id, group_id, user_id)
			VALUES (?, ?, ?)
			ON CONFLICT(group_id, user_id) DO NOTHING
		`, id, groupID, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to request")
			return
		}

		g, _ := fetchGroup(db, groupID)
		createNotification(db, g.CreatorID, "group_request", id, current.FirstName+" "+current.LastName+" requested to join "+g.Title)
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "request sent"})
	}
}

func GroupRequestStatus(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		groupID := utils.SlugID(r, "/api/groups/")
		if groupID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}
		var status, reqID string
		err := db.QueryRow(`SELECT id, status FROM group_requests WHERE group_id = ? AND user_id = ? ORDER BY created_at DESC LIMIT 1`, groupID, current.ID).Scan(&reqID, &status)
		if err != nil {
			utils.JSONResponse(w, http.StatusOK, map[string]string{"status": "none"})
			return
		}
		utils.JSONResponse(w, http.StatusOK, map[string]string{"status": status, "request_id": reqID})
	}
}

func CancelJoinRequest(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		groupID := utils.SlugID(r, "/api/groups/")
		if groupID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}
		_, _ = db.Exec(`DELETE FROM group_requests WHERE group_id = ? AND user_id = ? AND status = 'pending'`, groupID, current.ID)
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "request cancelled"})
	}
}

func UpdateGroupImage(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		groupID := utils.SlugID(r, "/api/groups/")
		if groupID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}
		if !isGroupAdmin(db, groupID, current.ID) {
			utils.JSONError(w, http.StatusForbidden, "only admins can change group image")
			return
		}
		if err := r.ParseMultipartForm(10 << 20); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid form data")
			return
		}
		imagePath, err := saveUploadedImage(r, "image")
		if err != nil || imagePath == "" {
			utils.JSONError(w, http.StatusBadRequest, "no valid image provided")
			return
		}
		_, _ = db.Exec(`UPDATE groups SET image_path = ? WHERE id = ?`, imagePath, groupID)
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "group image updated", "image_path": imagePath})
	}
}

func GetPendingInvitations(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		groupID := utils.SlugID(r, "/api/groups/")
		if groupID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}
		rows, err := db.Query(`
			SELECT gi.id, gi.invitee_id, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM group_invitations gi
			JOIN users u ON u.id = gi.invitee_id
			WHERE gi.group_id = ? AND gi.inviter_id = ? AND gi.status = 'pending'
		`, groupID, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed")
			return
		}
		defer rows.Close()

		type invite struct {
			ID   string            `json:"id"`
			User *models.PublicUser `json:"user"`
		}
		list := []invite{}
		for rows.Next() {
			var inv invite
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&inv.ID, &u.ID, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			inv.User = &u
			list = append(list, inv)
		}
		utils.JSONResponse(w, http.StatusOK, list)
	}
}

// GetGroupRequests lists pending join requests so the creator can accept or
// decline them from the group page.
func GetGroupRequests(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		groupID := utils.SlugID(r, "/api/groups/")
		if groupID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}
		g, err := fetchGroup(db, groupID)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "group not found")
			return
		}
		if g.CreatorID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "only the creator can view join requests")
			return
		}

		rows, err := db.Query(`
			SELECT gr.id, gr.user_id, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM group_requests gr
			JOIN users u ON u.id = gr.user_id
			WHERE gr.group_id = ? AND gr.status = 'pending'
			ORDER BY gr.created_at ASC
		`, groupID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed")
			return
		}
		defer rows.Close()

		type request struct {
			ID   string             `json:"id"`
			User *models.PublicUser `json:"user"`
		}
		list := []request{}
		for rows.Next() {
			var req request
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&req.ID, &u.ID, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			req.User = &u
			list = append(list, req)
		}
		utils.JSONResponse(w, http.StatusOK, list)
	}
}

func CancelInvitation(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		invID := utils.SlugID(r, "/api/group-invitations/")
		if invID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing invitation id")
			return
		}
		var inviterID string
		err := db.QueryRow(`SELECT inviter_id FROM group_invitations WHERE id = ? AND status = 'pending'`, invID).Scan(&inviterID)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "invitation not found")
			return
		}
		if inviterID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "you can only cancel your own invitations")
			return
		}
		_, _ = db.Exec(`DELETE FROM notifications WHERE type = 'group_invitation' AND related_id = ?`, invID)
		_, _ = db.Exec(`DELETE FROM group_invitations WHERE id = ?`, invID)
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "invitation cancelled"})
	}
}

func AcceptGroupInvitation(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		invID := utils.SlugID(r, "/api/group-invitations/")
		if invID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing invitation id")
			return
		}

		var groupID, inviteeID, inviterID string
		err := db.QueryRow(`SELECT group_id, invitee_id, inviter_id FROM group_invitations WHERE id = ? AND status = 'pending'`, invID).Scan(&groupID, &inviteeID, &inviterID)
		if err != nil || inviteeID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "not authorized")
			return
		}

		_, _ = db.Exec(`UPDATE group_invitations SET status = 'accepted' WHERE id = ?`, invID)
		_, _ = db.Exec(`INSERT OR IGNORE INTO group_members (group_id, user_id, role) VALUES (?, ?, 'member')`, groupID, current.ID)

		if g, err := fetchGroup(db, groupID); err == nil && inviterID != "" {
			createNotification(db, inviterID, "group_invitation_accepted", groupID, current.FirstName+" "+current.LastName+" accepted your invitation to "+g.Title)
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "joined"})
	}
}

func DeclineGroupInvitation(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		invID := utils.SlugID(r, "/api/group-invitations/")
		if invID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing invitation id")
			return
		}

		var inviteeID string
		err := db.QueryRow(`SELECT invitee_id FROM group_invitations WHERE id = ? AND status = 'pending'`, invID).Scan(&inviteeID)
		if err != nil || inviteeID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "not authorized")
			return
		}

		_, _ = db.Exec(`UPDATE group_invitations SET status = 'declined' WHERE id = ?`, invID)
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "declined"})
	}
}

func AcceptGroupRequest(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		reqID := utils.SlugID(r, "/api/group-requests/")
		if reqID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing request id")
			return
		}

		var groupID string
		err := db.QueryRow(`SELECT group_id FROM group_requests WHERE id = ? AND status = 'pending'`, reqID).Scan(&groupID)
		if err != nil {
			utils.JSONError(w, http.StatusForbidden, "not authorized")
			return
		}

		g, err := fetchGroup(db, groupID)
		if err != nil || g.CreatorID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "only creator can accept")
			return
		}

		var userID string
		_ = db.QueryRow(`SELECT user_id FROM group_requests WHERE id = ?`, reqID).Scan(&userID)
		_, _ = db.Exec(`UPDATE group_requests SET status = 'accepted' WHERE id = ?`, reqID)
		_, _ = db.Exec(`INSERT OR IGNORE INTO group_members (group_id, user_id, role) VALUES (?, ?, 'member')`, groupID, userID)

		if userID != "" {
			createNotification(db, userID, "group_request_accepted", groupID, "Your request to join "+g.Title+" was accepted")
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "accepted"})
	}
}

func DeclineGroupRequest(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		reqID := utils.SlugID(r, "/api/group-requests/")
		if reqID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing request id")
			return
		}

		var groupID string
		err := db.QueryRow(`SELECT group_id FROM group_requests WHERE id = ? AND status = 'pending'`, reqID).Scan(&groupID)
		if err != nil {
			utils.JSONError(w, http.StatusForbidden, "not authorized")
			return
		}

		g, err := fetchGroup(db, groupID)
		if err != nil || g.CreatorID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "only creator can decline")
			return
		}

		var userID string
		_ = db.QueryRow(`SELECT user_id FROM group_requests WHERE id = ?`, reqID).Scan(&userID)
		_, _ = db.Exec(`UPDATE group_requests SET status = 'declined' WHERE id = ?`, reqID)

		if userID != "" {
			createNotification(db, userID, "group_request_declined", groupID, "Your request to join "+g.Title+" was declined")
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "declined"})
	}
}

func GetGroupMembers(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		groupID := utils.SlugID(r, "/api/groups/")
		if groupID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}

		rows, err := db.Query(`
			SELECT gm.user_id, gm.role, gm.joined_at,
			       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM group_members gm
			JOIN users u ON u.id = gm.user_id
			WHERE gm.group_id = ?
		`, groupID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get members")
			return
		}
		defer rows.Close()

		members := []models.GroupMember{}
		for rows.Next() {
			var m models.GroupMember
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&m.UserID, &m.Role, &m.JoinedAt,
				&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.ID = m.UserID
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			m.User = &u
			members = append(members, m)
		}

		utils.JSONResponse(w, http.StatusOK, members)
	}
}

func isGroupMember(db *sql.DB, groupID, userID string) bool {
	var exists bool
	_ = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?)`, groupID, userID).Scan(&exists)
	return exists
}

func isGroupAdmin(db *sql.DB, groupID, userID string) bool {
	var role string
	err := db.QueryRow(`SELECT role FROM group_members WHERE group_id = ? AND user_id = ?`, groupID, userID).Scan(&role)
	return err == nil && role == "admin"
}

func fetchGroup(db *sql.DB, id string) (*models.Group, error) {
	var g models.Group
	var u models.PublicUser
	var nickname, avatarPath, groupImage sql.NullString
	err := db.QueryRow(`
		SELECT g.id, g.creator_id, g.title, g.description, g.image_path, g.created_at,
		       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
		FROM groups g
		JOIN users u ON u.id = g.creator_id
		WHERE g.id = ?
	`, id).Scan(&g.ID, &g.CreatorID, &g.Title, &g.Description, &groupImage, &g.CreatedAt,
		&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
	g.ImagePath = groupImage.String
	if err != nil {
		return nil, err
	}
	u.ID = g.CreatorID
	u.Nickname = nickname.String
	u.AvatarPath = avatarPath.String
	g.Creator = &u
	return &g, nil
}
