package handlers

import (
	"database/sql"
	"net/http"
	"backend/pkg/models"
	"backend/pkg/utils"
)

func GetNotifications(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		rows, err := db.Query(`
			SELECT id, user_id, type, related_id, message, is_read, created_at
			FROM notifications
			WHERE user_id = ?
			ORDER BY created_at DESC
		`, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get notifications")
			return
		}
		defer rows.Close()

		list := []models.Notification{}
		for rows.Next() {
			var n models.Notification
			_ = rows.Scan(&n.ID, &n.UserID, &n.Type, &n.RelatedID, &n.Message, &n.IsRead, &n.CreatedAt)
			list = append(list, n)
		}

		utils.JSONResponse(w, http.StatusOK, list)
	}
}

func ClearNotifications(db *sql.DB) http.HandlerFunc {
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
		_, _ = db.Exec(`DELETE FROM notifications WHERE user_id = ?`, current.ID)
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "notifications cleared"})
	}
}

func MarkNotificationRead(db *sql.DB) http.HandlerFunc {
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

		id := utils.SlugID(r, "/api/notifications/")
		if id == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing notification id")
			return
		}

		_, err := db.Exec(`UPDATE notifications SET is_read = 1 WHERE id = ? AND user_id = ?`, id, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to mark read")
			return
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "marked read"})
	}
}
