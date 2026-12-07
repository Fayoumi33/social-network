package handlers

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"backend/pkg/models"
	"backend/pkg/utils"
	"backend/pkg/websocket"
)

func GetConversations(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		type conv struct {
			User        *models.PublicUser `json:"user"`
			LastMessage string             `json:"last_message"`
			LastAt      string             `json:"last_at"`
			Type        string             `json:"type"`
		}

		var conversations []conv

		rows, err := db.Query(`
			SELECT
				other_id,
				u.email, u.first_name, u.last_name, u.nickname, u.avatar_path,
				last_content,
				last_at
			FROM (
				SELECT
					CASE WHEN sender_id = ? THEN receiver_id ELSE sender_id END AS other_id,
					content AS last_content,
					created_at AS last_at,
					ROW_NUMBER() OVER (
						PARTITION BY CASE WHEN sender_id = ? THEN receiver_id ELSE sender_id END
						ORDER BY created_at DESC
					) AS rn
				FROM messages
				WHERE receiver_id IS NOT NULL AND (sender_id = ? OR receiver_id = ?)
			) sub
			JOIN users u ON u.id = sub.other_id
			WHERE sub.rn = 1
			ORDER BY sub.last_at DESC
		`, current.ID, current.ID, current.ID, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get conversations")
			return
		}
		defer rows.Close()

		for rows.Next() {
			var c conv
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&u.ID, &u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath, &c.LastMessage, &c.LastAt)
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			c.User = &u
			c.Type = "private"
			conversations = append(conversations, c)
		}

		grows, err := db.Query(`
			SELECT g.id, g.title, g.image_path,
				COALESCE((SELECT content FROM messages WHERE group_id = g.id ORDER BY created_at DESC LIMIT 1), ''),
				COALESCE((SELECT created_at FROM messages WHERE group_id = g.id ORDER BY created_at DESC LIMIT 1), '')
			FROM groups g
			JOIN group_members gm ON gm.group_id = g.id
			WHERE gm.user_id = ?
		`, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get group conversations")
			return
		}
		defer grows.Close()

		for grows.Next() {
			var c conv
			var gID, gTitle string
			var gImage sql.NullString
			_ = grows.Scan(&gID, &gTitle, &gImage, &c.LastMessage, &c.LastAt)
			c.User = &models.PublicUser{ID: gID, FirstName: gTitle, AvatarPath: gImage.String}
			c.Type = "group"
			conversations = append(conversations, c)
		}

		if conversations == nil {
			conversations = []conv{}
		}

		utils.JSONResponse(w, http.StatusOK, conversations)
	}
}

func GetPrivateHistory(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		otherID := utils.SlugID(r, "/api/chats/")
		if otherID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing user id")
			return
		}

		// Opening the conversation clears its unread message notifications.
		_, _ = db.Exec(`UPDATE notifications SET is_read = 1 WHERE user_id = ? AND type = 'message' AND related_id = ?`, current.ID, otherID)

		rows, err := db.Query(`
			SELECT m.id, m.sender_id, m.receiver_id, m.content, m.created_at, m.edited_at,
			       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM messages m
			JOIN users u ON u.id = m.sender_id
			WHERE (m.sender_id = ? AND m.receiver_id = ?) OR (m.sender_id = ? AND m.receiver_id = ?)
			ORDER BY m.created_at ASC
		`, current.ID, otherID, otherID, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get history")
			return
		}
		defer rows.Close()

		messages := []models.Message{}
		for rows.Next() {
			var m models.Message
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			var editedAt sql.NullTime
			_ = rows.Scan(&m.ID, &m.SenderID, &m.ReceiverID, &m.Content, &m.CreatedAt, &editedAt,
				&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			if editedAt.Valid {
				m.EditedAt = &editedAt.Time
			}
			u.ID = m.SenderID
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			m.Sender = &u
			messages = append(messages, m)
		}

		utils.JSONResponse(w, http.StatusOK, messages)
	}
}

// loadOwnMessage fetches a message and verifies the current user is its sender.
// Writes the error response and returns nil when the check fails.
func loadOwnMessage(db *sql.DB, w http.ResponseWriter, messageID, userID string) *models.Message {
	var m models.Message
	var receiverID, groupID sql.NullString
	err := db.QueryRow(`SELECT id, sender_id, receiver_id, group_id, content, created_at FROM messages WHERE id = ?`, messageID).
		Scan(&m.ID, &m.SenderID, &receiverID, &groupID, &m.Content, &m.CreatedAt)
	if err != nil {
		utils.JSONError(w, http.StatusNotFound, "message not found")
		return nil
	}
	if m.SenderID != userID {
		utils.JSONError(w, http.StatusForbidden, "you can only modify your own messages")
		return nil
	}
	m.ReceiverID = receiverID.String
	m.GroupID = groupID.String
	return &m
}

// broadcastMessageEvent pushes a message event to everyone in the conversation.
func broadcastMessageEvent(hub *websocket.Hub, m *models.Message, eventType string, payload interface{}) {
	if m.GroupID != "" {
		hub.SendToUsers(hub.GroupMemberIDs(m.GroupID), eventType, payload)
	} else {
		hub.SendToUser(m.SenderID, eventType, payload)
		hub.SendToUser(m.ReceiverID, eventType, payload)
	}
}

func EditMessage(db *sql.DB, hub *websocket.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		messageID := utils.SlugID(r, "/api/messages/")
		if messageID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing message id")
			return
		}

		msg := loadOwnMessage(db, w, messageID, current.ID)
		if msg == nil {
			return
		}

		var req struct {
			Content string `json:"content"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		content := strings.TrimSpace(req.Content)
		if content == "" {
			utils.JSONError(w, http.StatusBadRequest, "message cannot be empty")
			return
		}
		if len(content) > 5000 {
			utils.JSONError(w, http.StatusBadRequest, "message must be 5000 characters or less")
			return
		}

		editedAt := time.Now().UTC()
		if _, err := db.Exec(`UPDATE messages SET content = ?, edited_at = ? WHERE id = ?`, content, editedAt, messageID); err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to edit message")
			return
		}
		msg.Content = content
		msg.EditedAt = &editedAt

		broadcastMessageEvent(hub, msg, "message_edited", msg)
		utils.JSONResponse(w, http.StatusOK, msg)
	}
}

func DeleteMessage(db *sql.DB, hub *websocket.Hub) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		messageID := utils.SlugID(r, "/api/messages/")
		if messageID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing message id")
			return
		}

		msg := loadOwnMessage(db, w, messageID, current.ID)
		if msg == nil {
			return
		}

		if _, err := db.Exec(`DELETE FROM messages WHERE id = ?`, messageID); err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to delete message")
			return
		}

		broadcastMessageEvent(hub, msg, "message_deleted", map[string]string{
			"id":          msg.ID,
			"sender_id":   msg.SenderID,
			"receiver_id": msg.ReceiverID,
			"group_id":    msg.GroupID,
		})
		utils.JSONResponse(w, http.StatusOK, map[string]string{"status": "deleted"})
	}
}

func GetGroupHistory(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		groupID := utils.SlugID(r, "/api/chats/group/")
		if groupID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}
		if !isGroupMember(db, groupID, current.ID) {
			utils.JSONError(w, http.StatusForbidden, "not a member")
			return
		}

		// Opening the group chat clears its unread message notifications.
		_, _ = db.Exec(`UPDATE notifications SET is_read = 1 WHERE user_id = ? AND type = 'group_message' AND related_id = ?`, current.ID, groupID)

		rows, err := db.Query(`
			SELECT m.id, m.sender_id, m.group_id, m.content, m.created_at, m.edited_at,
			       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM messages m
			JOIN users u ON u.id = m.sender_id
			WHERE m.group_id = ?
			ORDER BY m.created_at ASC
		`, groupID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get history")
			return
		}
		defer rows.Close()

		messages := []models.Message{}
		for rows.Next() {
			var m models.Message
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			var editedAt sql.NullTime
			_ = rows.Scan(&m.ID, &m.SenderID, &m.GroupID, &m.Content, &m.CreatedAt, &editedAt,
				&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			if editedAt.Valid {
				m.EditedAt = &editedAt.Time
			}
			u.ID = m.SenderID
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			m.Sender = &u
			messages = append(messages, m)
		}

		utils.JSONResponse(w, http.StatusOK, messages)
	}
}
