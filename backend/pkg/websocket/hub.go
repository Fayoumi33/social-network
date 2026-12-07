package websocket

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"

	"backend/pkg/models"
	"backend/pkg/utils"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Event is the envelope for every frame sent to clients.
// Type examples: "message", "error", "notification", "post", "post_updated",
// "post_deleted", "post_reaction", "comment", "comment_updated",
// "comment_deleted", "comment_reaction", "group_post".
type Event struct {
	Type    string      `json:"type"`
	Payload interface{} `json:"payload"`
}

// client wraps a connection with a write lock — gorilla/websocket does not
// allow concurrent writes on one connection.
type client struct {
	conn *websocket.Conn
	mu   sync.Mutex
}

func (c *client) send(data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.WriteMessage(websocket.TextMessage, data)
}

type Hub struct {
	mu          sync.RWMutex
	connections map[string]map[*client]struct{} // userID -> open sockets (multiple tabs)
	// viewing tracks which conversation each socket currently has open
	// ("user:<id>" or "group:<id>"), so no notification is created for it.
	viewing map[*client]string
	db      *sql.DB
}

func NewHub(db *sql.DB) *Hub {
	return &Hub{
		connections: make(map[string]map[*client]struct{}),
		viewing:     make(map[*client]string),
		db:          db,
	}
}

func (h *Hub) Handle(w http.ResponseWriter, r *http.Request, userID string) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Println("websocket upgrade error:", err)
		return
	}
	defer conn.Close()

	c := &client{conn: conn}
	h.mu.Lock()
	if h.connections[userID] == nil {
		h.connections[userID] = make(map[*client]struct{})
	}
	h.connections[userID][c] = struct{}{}
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.connections[userID], c)
		if len(h.connections[userID]) == 0 {
			delete(h.connections, userID)
		}
		delete(h.viewing, c)
		h.mu.Unlock()
	}()

	for {
		var in struct {
			Type       string `json:"type"`
			ReceiverID string `json:"receiver_id"`
			GroupID    string `json:"group_id"`
			Content    string `json:"content"`
		}
		if err := conn.ReadJSON(&in); err != nil {
			return
		}

		if in.Type == "viewing" {
			h.setViewing(c, in.ReceiverID, in.GroupID)
			continue
		}

		msg := models.Message{
			SenderID:   userID,
			ReceiverID: in.ReceiverID,
			GroupID:    in.GroupID,
			CreatedAt:  time.Now().UTC(),
		}

		content := strings.TrimSpace(in.Content)
		if content == "" {
			continue
		}
		// Tell the sender instead of silently dropping the message.
		if len(content) > 5000 {
			h.SendToUser(userID, "error", map[string]string{
				"content": "Message must be 5000 characters or less",
			})
			continue
		}
		msg.Content = content

		if msg.GroupID != "" {
			h.handleGroupMessage(&msg)
		} else if msg.ReceiverID != "" {
			h.handlePrivateMessage(&msg)
		}
	}
}

func (h *Hub) setViewing(c *client, peerID, groupID string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	switch {
	case peerID != "":
		h.viewing[c] = "user:" + peerID
	case groupID != "":
		h.viewing[c] = "group:" + groupID
	default:
		delete(h.viewing, c)
	}
}

// isViewing reports whether any of the user's open sockets has the
// given conversation on screen.
func (h *Hub) isViewing(userID, conversation string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	for c := range h.connections[userID] {
		if h.viewing[c] == conversation {
			return true
		}
	}
	return false
}

func (h *Hub) handlePrivateMessage(msg *models.Message) {
	// Allow if receiver has a public profile, or either side follows the other.
	allowed := false
	var isPublic bool
	err := h.db.QueryRow(`SELECT is_public FROM users WHERE id = ?`, msg.ReceiverID).Scan(&isPublic)
	if err == nil && isPublic {
		allowed = true
	}
	if !allowed {
		var status string
		err := h.db.QueryRow(`SELECT status FROM followers WHERE follower_id = ? AND followed_id = ? AND status = 'accepted'`, msg.ReceiverID, msg.SenderID).Scan(&status)
		if err == nil && status == "accepted" {
			allowed = true
		}
	}
	if !allowed {
		var status string
		err := h.db.QueryRow(`SELECT status FROM followers WHERE follower_id = ? AND followed_id = ? AND status = 'accepted'`, msg.SenderID, msg.ReceiverID).Scan(&status)
		if err == nil && status == "accepted" {
			allowed = true
		}
	}
	if !allowed {
		h.SendToUser(msg.SenderID, "error", map[string]string{
			"content": "You can only message users you follow or who follow you",
		})
		return
	}

	msg.Sender = h.fetchSender(msg.SenderID)

	id := utils.GenerateID()
	_, err = h.db.Exec(`INSERT INTO messages (id, sender_id, receiver_id, content) VALUES (?, ?, ?, ?)`, id, msg.SenderID, msg.ReceiverID, msg.Content)
	if err != nil {
		log.Println("failed to save message:", err)
		return
	}
	msg.ID = id

	if !h.isViewing(msg.ReceiverID, "user:"+msg.SenderID) {
		h.notifyMessage(msg.ReceiverID, msg.SenderID, "message", msg.SenderID, "sent you a message")
	}

	h.SendToUser(msg.SenderID, "message", msg)
	h.SendToUser(msg.ReceiverID, "message", msg)
}

// notifyMessage creates a chat notification and pushes it live, skipping
// duplicates while an unread one for the same conversation exists.
func (h *Hub) notifyMessage(userID, senderID, ntype, relatedID, suffix string) {
	var alreadyNotified bool
	_ = h.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM notifications WHERE user_id = ? AND type = ? AND related_id = ? AND is_read = 0)`, userID, ntype, relatedID).Scan(&alreadyNotified)
	if alreadyNotified {
		return
	}
	var senderName string
	if err := h.db.QueryRow(`SELECT first_name || ' ' || last_name FROM users WHERE id = ?`, senderID).Scan(&senderName); err != nil {
		return
	}
	id := utils.GenerateID()
	message := senderName + " " + suffix
	var createdAt time.Time
	if err := h.db.QueryRow(`INSERT INTO notifications (id, user_id, type, related_id, message) VALUES (?, ?, ?, ?, ?) RETURNING created_at`,
		id, userID, ntype, relatedID, message).Scan(&createdAt); err != nil {
		return
	}
	h.SendToUser(userID, "notification", models.Notification{
		ID:        id,
		UserID:    userID,
		Type:      ntype,
		RelatedID: relatedID,
		Message:   message,
		CreatedAt: createdAt,
	})
}

func (h *Hub) handleGroupMessage(msg *models.Message) {
	var isMember bool
	_ = h.db.QueryRow(`SELECT EXISTS(SELECT 1 FROM group_members WHERE group_id = ? AND user_id = ?)`, msg.GroupID, msg.SenderID).Scan(&isMember)
	if !isMember {
		h.SendToUser(msg.SenderID, "error", map[string]string{
			"content": "You are not a member of this group",
		})
		return
	}

	msg.Sender = h.fetchSender(msg.SenderID)

	id := utils.GenerateID()
	_, err := h.db.Exec(`INSERT INTO messages (id, sender_id, group_id, content) VALUES (?, ?, ?, ?)`, id, msg.SenderID, msg.GroupID, msg.Content)
	if err != nil {
		log.Println("failed to save group message:", err)
		return
	}
	msg.ID = id

	var groupTitle string
	_ = h.db.QueryRow(`SELECT title FROM groups WHERE id = ?`, msg.GroupID).Scan(&groupTitle)

	memberIDs := h.GroupMemberIDs(msg.GroupID)
	for _, uid := range memberIDs {
		if uid != msg.SenderID && !h.isViewing(uid, "group:"+msg.GroupID) {
			h.notifyMessage(uid, msg.SenderID, "group_message", msg.GroupID, "sent a message in "+groupTitle)
		}
	}
	h.SendToUsers(memberIDs, "message", msg)
}

func (h *Hub) fetchSender(userID string) *models.PublicUser {
	var u models.PublicUser
	var nickname, avatarPath sql.NullString
	err := h.db.QueryRow(`SELECT id, email, first_name, last_name, nickname, avatar_path FROM users WHERE id = ?`, userID).
		Scan(&u.ID, &u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
	if err != nil {
		return nil
	}
	u.Nickname = nickname.String
	u.AvatarPath = avatarPath.String
	return &u
}

// GroupMemberIDs returns the user IDs of all members of a group.
func (h *Hub) GroupMemberIDs(groupID string) []string {
	rows, err := h.db.Query(`SELECT user_id FROM group_members WHERE group_id = ?`, groupID)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var uid string
		if rows.Scan(&uid) == nil {
			ids = append(ids, uid)
		}
	}
	return ids
}

// SendToUser pushes an event to every open socket of one user.
func (h *Hub) SendToUser(userID, eventType string, payload interface{}) {
	data, err := json.Marshal(Event{Type: eventType, Payload: payload})
	if err != nil {
		return
	}
	h.mu.RLock()
	clients := make([]*client, 0, len(h.connections[userID]))
	for c := range h.connections[userID] {
		clients = append(clients, c)
	}
	h.mu.RUnlock()
	for _, c := range clients {
		c.send(data)
	}
}

// SendToUsers pushes an event to each user in the list.
func (h *Hub) SendToUsers(userIDs []string, eventType string, payload interface{}) {
	for _, id := range userIDs {
		h.SendToUser(id, eventType, payload)
	}
}

// Broadcast pushes an event to every connected user.
func (h *Hub) Broadcast(eventType string, payload interface{}) {
	data, err := json.Marshal(Event{Type: eventType, Payload: payload})
	if err != nil {
		return
	}
	h.mu.RLock()
	var clients []*client
	for _, conns := range h.connections {
		for c := range conns {
			clients = append(clients, c)
		}
	}
	h.mu.RUnlock()
	for _, c := range clients {
		c.send(data)
	}
}
