package handlers

import (
	"database/sql"
	"net/http"

	"backend/pkg/models"
	"backend/pkg/utils"
)

func SearchUsers(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		if current == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}

		q := r.URL.Query().Get("q")
		if len(q) < 1 {
			utils.JSONResponse(w, http.StatusOK, []models.PublicUser{})
			return
		}

		rows, err := db.Query(`
			SELECT id, email, first_name, last_name, nickname, avatar_path
			FROM users
			WHERE id != ? AND (
				first_name LIKE '%' || ? || '%' OR
				last_name LIKE '%' || ? || '%' OR
				nickname LIKE '%' || ? || '%' OR
				email LIKE '%' || ? || '%'
			)
			LIMIT 20
		`, current.ID, q, q, q, q)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "search failed")
			return
		}
		defer rows.Close()

		users := []models.PublicUser{}
		for rows.Next() {
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&u.ID, &u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			users = append(users, u)
		}

		utils.JSONResponse(w, http.StatusOK, users)
	}
}

func GetProfile(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := utils.SlugID(r, "/api/users/")
		if id == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing user id")
			return
		}

		profile, err := fetchUserByID(db, id)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "user not found")
			return
		}

		current := getCurrentUser(r)
		isOwner := current != nil && current.ID == id
		isFollower := false
		if current != nil && !isOwner {
			isFollower = checkFollowAccepted(db, current.ID, id)
		}

		if !profile.IsPublic && !isOwner && !isFollower {
			limited := models.User{
				ID:         profile.ID,
				FirstName:  profile.FirstName,
				LastName:   profile.LastName,
				AvatarPath: profile.AvatarPath,
				IsPublic:   profile.IsPublic,
			}
			utils.JSONResponse(w, http.StatusOK, limited)
			return
		}

		utils.JSONResponse(w, http.StatusOK, profile)
	}
}

func UpdateProfile(db *sql.DB) http.HandlerFunc {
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

		var req struct {
			FirstName string `json:"first_name"`
			LastName  string `json:"last_name"`
			Nickname  string `json:"nickname"`
			AboutMe   string `json:"about_me"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}

		if err := validateName(req.FirstName, "first name"); err != "" {
			utils.JSONError(w, http.StatusBadRequest, err)
			return
		}
		if err := validateName(req.LastName, "last name"); err != "" {
			utils.JSONError(w, http.StatusBadRequest, err)
			return
		}
		if req.Nickname != "" && len(req.Nickname) > 30 {
			utils.JSONError(w, http.StatusBadRequest, "nickname must be 30 characters or less")
			return
		}
		if len(req.AboutMe) > 500 {
			utils.JSONError(w, http.StatusBadRequest, "about me must be 500 characters or less")
			return
		}

		_, err := db.Exec(`
			UPDATE users SET first_name = ?, last_name = ?, nickname = ?, about_me = ? WHERE id = ?
		`, req.FirstName, req.LastName, req.Nickname, req.AboutMe, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to update profile")
			return
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "profile updated"})
	}
}

func ChangePassword(db *sql.DB) http.HandlerFunc {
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

		var req struct {
			OldPassword string `json:"old_password"`
			NewPassword string `json:"new_password"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}

		if req.OldPassword == "" || req.NewPassword == "" {
			utils.JSONError(w, http.StatusBadRequest, "both old and new passwords are required")
			return
		}

		var hash string
		err := db.QueryRow(`SELECT password_hash FROM users WHERE id = ?`, current.ID).Scan(&hash)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to verify password")
			return
		}
		if !utils.CheckPassword(req.OldPassword, hash) {
			utils.JSONError(w, http.StatusForbidden, "current password is incorrect")
			return
		}

		if err := validatePassword(req.NewPassword); err != "" {
			utils.JSONError(w, http.StatusBadRequest, err)
			return
		}

		newHash, err := utils.HashPassword(req.NewPassword)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to hash password")
			return
		}

		_, err = db.Exec(`UPDATE users SET password_hash = ? WHERE id = ?`, newHash, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to update password")
			return
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "password changed"})
	}
}

func ChangeAvatar(db *sql.DB) http.HandlerFunc {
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

		if err := r.ParseMultipartForm(10 << 20); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid form data")
			return
		}

		avatarPath, err := saveUploadedImage(r, "avatar")
		if err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid image type (only JPEG, PNG, GIF allowed)")
			return
		}
		if avatarPath == "" {
			utils.JSONError(w, http.StatusBadRequest, "no image provided")
			return
		}

		_, err = db.Exec(`UPDATE users SET avatar_path = ? WHERE id = ?`, avatarPath, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to update avatar")
			return
		}

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "avatar updated", "avatar_path": avatarPath})
	}
}

func UpdatePrivacy(db *sql.DB) http.HandlerFunc {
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

		var req struct {
			IsPublic bool `json:"is_public"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}

		_, err := db.Exec(`UPDATE users SET is_public = ? WHERE id = ?`, req.IsPublic, current.ID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to update privacy")
			return
		}

		utils.JSONResponse(w, http.StatusOK, map[string]bool{"is_public": req.IsPublic})
	}
}

func GetFollowers(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := utils.SlugID(r, "/api/users/")
		if id == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing user id")
			return
		}
		canView, err := canViewFullProfile(r, db, id)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "user not found")
			return
		}
		if !canView {
			utils.JSONResponse(w, http.StatusOK, []models.PublicUser{})
			return
		}

		rows, err := db.Query(`
			SELECT f.id, f.follower_id, u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM followers f
			JOIN users u ON u.id = f.follower_id
			WHERE f.followed_id = ? AND f.status = 'accepted'
		`, id)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get followers")
			return
		}
		defer rows.Close()

		list := []models.PublicUser{}
		for rows.Next() {
			var f models.Follower
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&f.ID, &u.ID, &u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			list = append(list, u)
		}

		utils.JSONResponse(w, http.StatusOK, list)
	}
}

func GetFollowing(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := utils.SlugID(r, "/api/users/")
		if id == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing user id")
			return
		}
		canView, err := canViewFullProfile(r, db, id)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "user not found")
			return
		}
		if !canView {
			utils.JSONResponse(w, http.StatusOK, []models.PublicUser{})
			return
		}

		rows, err := db.Query(`
			SELECT f.id, f.followed_id, u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM followers f
			JOIN users u ON u.id = f.followed_id
			WHERE f.follower_id = ? AND f.status = 'accepted'
		`, id)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get following")
			return
		}
		defer rows.Close()

		list := []models.PublicUser{}
		for rows.Next() {
			var f models.Follower
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&f.ID, &u.ID, &u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			list = append(list, u)
		}

		utils.JSONResponse(w, http.StatusOK, list)
	}
}

func GetUserPosts(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := utils.SlugID(r, "/api/users/")
		if id == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing user id")
			return
		}
		canView, err := canViewFullProfile(r, db, id)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "user not found")
			return
		}
		if !canView {
			utils.JSONResponse(w, http.StatusOK, []models.Post{})
			return
		}

		current := getCurrentUser(r)
		viewerID := ""
		if current != nil {
			viewerID = current.ID
		}

		posts, err := visiblePostsForUser(db, id, viewerID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get posts")
			return
		}

		utils.JSONResponse(w, http.StatusOK, posts)
	}
}

func canViewFullProfile(r *http.Request, db *sql.DB, userID string) (bool, error) {
	profile, err := fetchUserByID(db, userID)
	if err != nil {
		return false, err
	}

	current := getCurrentUser(r)
	isOwner := current != nil && current.ID == userID
	isFollower := false
	if current != nil && !isOwner {
		isFollower = checkFollowAccepted(db, current.ID, userID)
	}

	return profile.IsPublic || isOwner || isFollower, nil
}

func fetchUserByID(db *sql.DB, id string) (*models.User, error) {
	var u models.User
	var nickname, aboutMe, avatarPath sql.NullString
	err := db.QueryRow(`
		SELECT id, email, first_name, last_name, dob, nickname, about_me, avatar_path, is_public, created_at
		FROM users WHERE id = ?
	`, id).Scan(&u.ID, &u.Email, &u.FirstName, &u.LastName, &u.DOB, &nickname, &aboutMe, &avatarPath, &u.IsPublic, &u.CreatedAt)
	if err != nil {
		return nil, err
	}
	u.Nickname = nickname.String
	u.AboutMe = aboutMe.String
	u.AvatarPath = avatarPath.String
	return &u, nil
}

func checkFollowAccepted(db *sql.DB, followerID, followedID string) bool {
	var status string
	err := db.QueryRow(`SELECT status FROM followers WHERE follower_id = ? AND followed_id = ?`, followerID, followedID).Scan(&status)
	return err == nil && status == "accepted"
}

func toPublicUser(u *models.User) *models.PublicUser {
	if u == nil {
		return nil
	}
	return &models.PublicUser{
		ID:         u.ID,
		Email:      u.Email,
		FirstName:  u.FirstName,
		LastName:   u.LastName,
		Nickname:   u.Nickname,
		AvatarPath: u.AvatarPath,
	}
}
