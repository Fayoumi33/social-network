package handlers

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"backend/pkg/models"
	"backend/pkg/utils"
)

func CreateEvent(db *sql.DB) http.HandlerFunc {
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
			Title       string `json:"title"`
			Description string `json:"description"`
			EventTime   string `json:"event_time"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}

		title := strings.TrimSpace(req.Title)
		description := strings.TrimSpace(req.Description)

		if title == "" {
			utils.JSONError(w, http.StatusBadRequest, "event title is required")
			return
		}
		if len(title) > 100 {
			utils.JSONError(w, http.StatusBadRequest, "event title must be 100 characters or less")
			return
		}
		if len(description) > 1000 {
			utils.JSONError(w, http.StatusBadRequest, "event description must be 1000 characters or less")
			return
		}

		if strings.TrimSpace(req.EventTime) == "" {
			utils.JSONError(w, http.StatusBadRequest, "event date/time is required")
			return
		}

		t, err := time.Parse(time.RFC3339, req.EventTime)
		if err != nil {
			t, err = time.Parse("2006-01-02T15:04", req.EventTime)
			if err != nil {
				utils.JSONError(w, http.StatusBadRequest, "invalid event time format")
				return
			}
		}

		if t.Before(time.Now()) {
			utils.JSONError(w, http.StatusBadRequest, "event time must be in the future")
			return
		}

		id := utils.GenerateID()
		_, err = db.Exec(`INSERT INTO events (id, group_id, creator_id, title, description, event_time) VALUES (?, ?, ?, ?, ?, ?)`,
			id, groupID, current.ID, title, description, t)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to create event")
			return
		}

		rows, _ := db.Query(`SELECT user_id FROM group_members WHERE group_id = ? AND user_id != ?`, groupID, current.ID)
		for rows.Next() {
			var uid string
			_ = rows.Scan(&uid)
			createNotification(db, uid, "event_created", id, "New event in group: "+title)
		}
		rows.Close()

		utils.JSONResponse(w, http.StatusCreated, models.Event{ID: id, GroupID: groupID, CreatorID: current.ID, Title: title, Description: description, EventTime: t})
	}
}

func GetEvents(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		groupID := utils.SlugID(r, "/api/groups/")
		if groupID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing group id")
			return
		}

		current := getCurrentUser(r)
		if current == nil || !isGroupMember(db, groupID, current.ID) {
			utils.JSONError(w, http.StatusForbidden, "not a member")
			return
		}

		rows, err := db.Query(`
			SELECT e.id, e.group_id, e.creator_id, e.title, e.description, e.event_time, e.created_at,
			       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM events e
			JOIN users u ON u.id = e.creator_id
			WHERE e.group_id = ?
			ORDER BY e.event_time ASC
		`, groupID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get events")
			return
		}
		defer rows.Close()

		events := []models.Event{}
		for rows.Next() {
			var e models.Event
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&e.ID, &e.GroupID, &e.CreatorID, &e.Title, &e.Description, &e.EventTime, &e.CreatedAt,
				&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.ID = e.CreatorID
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			e.Creator = &u
			_ = db.QueryRow(`SELECT response FROM event_responses WHERE event_id = ? AND user_id = ?`, e.ID, current.ID).Scan(&e.MyResponse)
			db.QueryRow(`SELECT COUNT(*) FROM event_responses WHERE event_id = ? AND response = 'going'`, e.ID).Scan(&e.GoingCount)
			db.QueryRow(`SELECT COUNT(*) FROM event_responses WHERE event_id = ? AND response = 'not_going'`, e.ID).Scan(&e.NotGoingCount)
			events = append(events, e)
		}

		utils.JSONResponse(w, http.StatusOK, events)
	}
}

func RespondEvent(db *sql.DB) http.HandlerFunc {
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

		eventID := utils.SlugID(r, "/api/events/")
		if eventID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing event id")
			return
		}

		var req struct {
			Response string `json:"response"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if req.Response != "going" && req.Response != "not_going" {
			utils.JSONError(w, http.StatusBadRequest, "response must be 'going' or 'not_going'")
			return
		}

		var groupID string
		err := db.QueryRow(`SELECT group_id FROM events WHERE id = ?`, eventID).Scan(&groupID)
		if err != nil || !isGroupMember(db, groupID, current.ID) {
			utils.JSONError(w, http.StatusForbidden, "not authorized")
			return
		}

		_, err = db.Exec(`
			INSERT INTO event_responses (event_id, user_id, response)
			VALUES (?, ?, ?)
			ON CONFLICT(event_id, user_id) DO UPDATE SET response = excluded.response
		`, eventID, current.ID, req.Response)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to respond")
			return
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "response recorded"})
	}
}
