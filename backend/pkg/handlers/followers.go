package handlers

import (
	"database/sql"
	"net/http"
	"time"

	"backend/pkg/models"
	"backend/pkg/utils"
)

func FollowUser(db *sql.DB) http.HandlerFunc {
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

		followedID := utils.SlugID(r, "/api/users/")
		if followedID == "" || followedID == current.ID {
			utils.JSONError(w, http.StatusBadRequest, "invalid user")
			return
		}

		var targetIsPublic bool
		err := db.QueryRow(`SELECT is_public FROM users WHERE id = ?`, followedID).Scan(&targetIsPublic)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "user not found")
			return
		}

		// A request that is already pending or accepted is a no-op — repeated
		// clicks must not re-notify the target.
		var existingStatus string
		err = db.QueryRow(`SELECT status FROM followers WHERE follower_id = ? AND followed_id = ?`, current.ID, followedID).Scan(&existingStatus)
		if err == nil && (existingStatus == "pending" || existingStatus == "accepted") {
			utils.JSONResponse(w, http.StatusOK, map[string]string{"status": existingStatus})
			return
		}

		status := "pending"
		if targetIsPublic {
			status = "accepted"
		}

		id := utils.GenerateID()
		_, err = db.Exec(`
			INSERT INTO followers (id, follower_id, followed_id, status)
			VALUES (?, ?, ?, ?)
			ON CONFLICT(follower_id, followed_id) DO UPDATE SET status = excluded.status
		`, id, current.ID, followedID, status)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to follow")
			return
		}

		// On conflict the row keeps its original id — notifications must
		// reference the real row or Accept/Decline from them breaks.
		var rowID string
		if err := db.QueryRow(`SELECT id FROM followers WHERE follower_id = ? AND followed_id = ?`, current.ID, followedID).Scan(&rowID); err != nil {
			rowID = id
		}

		if !targetIsPublic {
			notifyOnce(db, followedID, "follow_request", rowID, current.FirstName+" "+current.LastName+" wants to follow you")
		} else {
			notifyOnce(db, followedID, "new_follower", rowID, current.FirstName+" "+current.LastName+" started following you")
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"status": status})
	}
}

func UnfollowUser(db *sql.DB) http.HandlerFunc {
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

		followedID := utils.SlugID(r, "/api/users/")
		if followedID == "" {
			utils.JSONError(w, http.StatusBadRequest, "invalid user")
			return
		}

		_, err := db.Exec(`DELETE FROM followers WHERE follower_id = ? AND followed_id = ?`, current.ID, followedID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to unfollow")
			return
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "unfollowed"})
	}
}

func AcceptFollow(db *sql.DB) http.HandlerFunc {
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

		followID := utils.SlugID(r, "/api/followers/")
		if followID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing follow id")
			return
		}

		var followedID string
		err := db.QueryRow(`SELECT followed_id FROM followers WHERE id = ? AND status = 'pending'`, followID).Scan(&followedID)
		if err != nil || followedID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "not authorized")
			return
		}

		_, err = db.Exec(`UPDATE followers SET status = 'accepted' WHERE id = ?`, followID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to accept")
			return
		}

		var followerID string
		_ = db.QueryRow(`SELECT follower_id FROM followers WHERE id = ?`, followID).Scan(&followerID)
		if followerID != "" {
			createNotification(db, followerID, "follow_accepted", current.ID, current.FirstName+" "+current.LastName+" accepted your follow request")
		}

		alreadyFollowingBack := checkFollowAccepted(db, current.ID, followerID)

		utils.JSONResponse(w, http.StatusOK, map[string]interface{}{
			"message":         "accepted",
			"follower_id":     followerID,
			"can_follow_back": !alreadyFollowingBack,
		})
	}
}

func DeclineFollow(db *sql.DB) http.HandlerFunc {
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

		followID := utils.SlugID(r, "/api/followers/")
		if followID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing follow id")
			return
		}

		var followedID string
		err := db.QueryRow(`SELECT followed_id FROM followers WHERE id = ? AND status = 'pending'`, followID).Scan(&followedID)
		if err != nil || followedID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "not authorized")
			return
		}

		_, err = db.Exec(`UPDATE followers SET status = 'declined' WHERE id = ?`, followID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to decline")
			return
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "declined"})
	}
}

func FollowStatus(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		followedID := utils.SlugID(r, "/api/users/")
		if followedID == "" || followedID == current.ID {
			utils.JSONError(w, http.StatusBadRequest, "invalid user")
			return
		}

		var status string
		var id string
		err := db.QueryRow(`SELECT id, status FROM followers WHERE follower_id = ? AND followed_id = ?`, current.ID, followedID).Scan(&id, &status)
		if err == sql.ErrNoRows {
			utils.JSONResponse(w, http.StatusOK, map[string]string{"status": "none"})
			return
		}
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed")
			return
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"id": id, "status": status})
	}
}

// notifyOnce creates a notification unless an identical one is still unread,
// so repeated follow/unfollow cycles cannot spam the target.
func notifyOnce(db *sql.DB, userID, ntype, relatedID, message string) {
	var exists bool
	_ = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM notifications WHERE user_id = ? AND type = ? AND message = ? AND is_read = 0)`,
		userID, ntype, message).Scan(&exists)
	if exists {
		return
	}
	createNotification(db, userID, ntype, relatedID, message)
}

func createNotification(db *sql.DB, userID, ntype, relatedID, message string) {
	id := utils.GenerateID()
	var createdAt time.Time
	err := db.QueryRow(`INSERT INTO notifications (id, user_id, type, related_id, message) VALUES (?, ?, ?, ?, ?) RETURNING created_at`,
		id, userID, ntype, relatedID, message).Scan(&createdAt)
	if err != nil {
		return
	}
	pushToUser(userID, "notification", models.Notification{
		ID:        id,
		UserID:    userID,
		Type:      ntype,
		RelatedID: relatedID,
		Message:   message,
		CreatedAt: createdAt,
	})
}
