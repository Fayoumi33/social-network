package handlers

import (
	"database/sql"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"

	"backend/pkg/middleware"
	"backend/pkg/models"
	"backend/pkg/websocket"
)

// wsHub lets handlers push real-time events to connected clients.
// It is nil in tests that never call SetHub.
var wsHub *websocket.Hub

func SetHub(h *websocket.Hub) {
	wsHub = h
}

func pushToUser(userID, eventType string, payload interface{}) {
	if wsHub != nil {
		wsHub.SendToUser(userID, eventType, payload)
	}
}

func pushToUsers(userIDs []string, eventType string, payload interface{}) {
	if wsHub != nil {
		wsHub.SendToUsers(userIDs, eventType, payload)
	}
}

func pushBroadcast(eventType string, payload interface{}) {
	if wsHub != nil {
		wsHub.Broadcast(eventType, payload)
	}
}

func pushToGroup(groupID, eventType string, payload interface{}) {
	if wsHub != nil {
		wsHub.SendToUsers(wsHub.GroupMemberIDs(groupID), eventType, payload)
	}
}

func getCurrentUser(r *http.Request) *models.User {
	return middleware.GetUser(r)
}

func saveFile(file multipart.File, dest string) error {
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, file)
	return err
}

func scanPublicUserNoID(rows *sql.Rows, u *models.PublicUser) error {
	var nickname, avatarPath sql.NullString
	err := rows.Scan(&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
	u.Nickname = nickname.String
	u.AvatarPath = avatarPath.String
	return err
}

func scanPublicUserWithID(rows *sql.Rows, u *models.PublicUser) error {
	var nickname, avatarPath sql.NullString
	err := rows.Scan(&u.ID, &u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
	u.Nickname = nickname.String
	u.AvatarPath = avatarPath.String
	return err
}

func ptr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func str(s string) string {
	return s
}
