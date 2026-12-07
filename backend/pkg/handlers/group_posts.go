package handlers

import (
	"database/sql"
	"net/http"
	"strings"
	"time"

	"backend/pkg/models"
	"backend/pkg/utils"
)

func CreateGroupPost(db *sql.DB) http.HandlerFunc {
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

		if err := r.ParseMultipartForm(10 << 20); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid form")
			return
		}

		content := strings.TrimSpace(r.FormValue("content"))
		imagePath, err := saveUploadedImage(r, "image")
		if err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid image type (only JPEG, PNG, GIF allowed)")
			return
		}

		if content == "" && imagePath == "" {
			utils.JSONError(w, http.StatusBadRequest, "post must have content or an image")
			return
		}
		if len(content) > 5000 {
			utils.JSONError(w, http.StatusBadRequest, "post content must be 5000 characters or less")
			return
		}

		id := utils.GenerateID()
		var createdAt time.Time
		err = db.QueryRow(`INSERT INTO posts (id, user_id, content, image_path, privacy, group_id) VALUES (?, ?, ?, ?, 'public', ?) RETURNING created_at`,
			id, current.ID, content, imagePath, groupID).Scan(&createdAt)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to create post")
			return
		}

		post := models.Post{ID: id, UserID: current.ID, Content: content, ImagePath: imagePath, CreatedAt: createdAt, Author: toPublicUser(current)}
		pushToGroup(groupID, "group_post", map[string]interface{}{"group_id": groupID, "post": post})
		utils.JSONResponse(w, http.StatusCreated, post)
	}
}

func GetGroupPosts(db *sql.DB) http.HandlerFunc {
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
			SELECT p.id, p.user_id, p.content, p.image_path, p.created_at,
			       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM posts p
			JOIN users u ON u.id = p.user_id
			WHERE p.group_id = ?
			ORDER BY p.created_at DESC
		`, groupID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get group posts")
			return
		}
		defer rows.Close()

		posts := []models.Post{}
		for rows.Next() {
			var p models.Post
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&p.ID, &p.UserID, &p.Content, &p.ImagePath, &p.CreatedAt,
				&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.ID = p.UserID
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			p.Author = &u
			p.LikeCount, p.DislikeCount, p.MyReaction = PostLikeCounts(db, p.ID, current.ID)
			_ = db.QueryRow(`SELECT COUNT(*) FROM comments WHERE post_id = ?`, p.ID).Scan(&p.CommentCount)
			posts = append(posts, p)
		}

		utils.JSONResponse(w, http.StatusOK, posts)
	}
}
