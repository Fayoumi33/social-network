package handlers

import (
	"database/sql"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"backend/pkg/models"
	"backend/pkg/utils"
)

func CreatePost(db *sql.DB) http.HandlerFunc {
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
			utils.JSONError(w, http.StatusBadRequest, "invalid form")
			return
		}

		content := strings.TrimSpace(r.FormValue("content"))
		privacy := r.FormValue("privacy")
		if privacy == "" {
			privacy = "public"
		}
		if privacy != "public" && privacy != "almost_private" && privacy != "private" {
			utils.JSONError(w, http.StatusBadRequest, "invalid privacy")
			return
		}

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
		err = db.QueryRow(`INSERT INTO posts (id, user_id, content, image_path, privacy) VALUES (?, ?, ?, ?, ?) RETURNING created_at`,
			id, current.ID, content, imagePath, privacy).Scan(&createdAt)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to create post")
			return
		}

		allowedIDs := []string{}
		if privacy == "private" {
			allowed := r.Form["allowed_users"]
			for _, uid := range allowed {
				uid = strings.TrimSpace(uid)
				if uid == "" {
					continue
				}
				_, _ = db.Exec(`INSERT OR IGNORE INTO post_visibility (post_id, user_id) VALUES (?, ?)`, id, uid)
				allowedIDs = append(allowedIDs, uid)
			}
		}

		post := models.Post{
			ID:        id,
			UserID:    current.ID,
			Content:   content,
			ImagePath: imagePath,
			Privacy:   privacy,
			CreatedAt: createdAt,
			Author:    toPublicUser(current),
		}

		// Push the new post live to everyone allowed to see it.
		switch privacy {
		case "public":
			pushBroadcast("post", post)
		case "almost_private":
			ids := []string{current.ID}
			rows, err := db.Query(`SELECT follower_id FROM followers WHERE followed_id = ? AND status = 'accepted'`, current.ID)
			if err == nil {
				for rows.Next() {
					var uid string
					if rows.Scan(&uid) == nil {
						ids = append(ids, uid)
					}
				}
				rows.Close()
			}
			pushToUsers(ids, "post", post)
		case "private":
			pushToUsers(append(allowedIDs, current.ID), "post", post)
		}

		utils.JSONResponse(w, http.StatusCreated, post)
	}
}

func DeletePost(db *sql.DB) http.HandlerFunc {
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

		postID := utils.SlugID(r, "/api/posts/")
		if postID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing post id")
			return
		}

		var ownerID string
		err := db.QueryRow(`SELECT user_id FROM posts WHERE id = ?`, postID).Scan(&ownerID)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "post not found")
			return
		}
		if ownerID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "you can only delete your own posts")
			return
		}

		_, _ = db.Exec(`DELETE FROM posts WHERE id = ?`, postID)
		pushBroadcast("post_deleted", map[string]string{"post_id": postID})
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "post deleted"})
	}
}

func EditPost(db *sql.DB) http.HandlerFunc {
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

		postID := utils.SlugID(r, "/api/posts/")
		if postID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing post id")
			return
		}

		var ownerID string
		err := db.QueryRow(`SELECT user_id FROM posts WHERE id = ?`, postID).Scan(&ownerID)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "post not found")
			return
		}
		if ownerID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "you can only edit your own posts")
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
			utils.JSONError(w, http.StatusBadRequest, "post content cannot be empty")
			return
		}
		if len(content) > 5000 {
			utils.JSONError(w, http.StatusBadRequest, "post content must be 5000 characters or less")
			return
		}

		_, err = db.Exec(`UPDATE posts SET content = ? WHERE id = ?`, content, postID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to update post")
			return
		}

		pushBroadcast("post_updated", map[string]string{"post_id": postID, "content": content})
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "post updated"})
	}
}

func EditComment(db *sql.DB) http.HandlerFunc {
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

		commentID := utils.SlugID(r, "/api/comments/")
		if commentID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing comment id")
			return
		}

		var ownerID string
		err := db.QueryRow(`SELECT user_id FROM comments WHERE id = ?`, commentID).Scan(&ownerID)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "comment not found")
			return
		}
		if ownerID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "you can only edit your own comments")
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
			utils.JSONError(w, http.StatusBadRequest, "comment content cannot be empty")
			return
		}
		if len(content) > 2000 {
			utils.JSONError(w, http.StatusBadRequest, "comment must be 2000 characters or less")
			return
		}

		_, err = db.Exec(`UPDATE comments SET content = ? WHERE id = ?`, content, commentID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to update comment")
			return
		}

		var postID string
		_ = db.QueryRow(`SELECT post_id FROM comments WHERE id = ?`, commentID).Scan(&postID)
		pushBroadcast("comment_updated", map[string]string{"comment_id": commentID, "post_id": postID, "content": content})
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "comment updated"})
	}
}

func DeleteComment(db *sql.DB) http.HandlerFunc {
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

		commentID := utils.SlugID(r, "/api/comments/")
		if commentID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing comment id")
			return
		}

		var ownerID, postID string
		err := db.QueryRow(`SELECT user_id, post_id FROM comments WHERE id = ?`, commentID).Scan(&ownerID, &postID)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "comment not found")
			return
		}
		if ownerID != current.ID {
			utils.JSONError(w, http.StatusForbidden, "you can only delete your own comments")
			return
		}

		_, _ = db.Exec(`DELETE FROM comments WHERE id = ?`, commentID)
		pushBroadcast("comment_deleted", map[string]string{"comment_id": commentID, "post_id": postID})
		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "comment deleted"})
	}
}

func GetFeed(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		viewerID := ""
		if current != nil {
			viewerID = current.ID
		}

		query := `
			SELECT p.id, p.user_id, p.content, p.image_path, p.privacy, p.created_at,
			       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM posts p
			JOIN users u ON u.id = p.user_id
			WHERE p.group_id IS NULL AND (p.privacy = 'public'
		`
		args := []interface{}{}

		if viewerID != "" {
			query += ` OR p.user_id = ? OR (
				p.privacy = 'almost_private' AND p.user_id IN (
					SELECT followed_id FROM followers WHERE follower_id = ? AND status = 'accepted'
				)
			) OR (
				p.privacy = 'private' AND p.id IN (
					SELECT post_id FROM post_visibility WHERE user_id = ?
				)
			)`
			args = append(args, viewerID, viewerID, viewerID)
		}
		query += `) ORDER BY p.created_at DESC LIMIT 100`

		rows, err := db.Query(query, args...)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get feed")
			return
		}
		defer rows.Close()

		posts := []models.Post{}
		for rows.Next() {
			var p models.Post
			var u models.PublicUser
			var nickname, avatarPath sql.NullString
			_ = rows.Scan(&p.ID, &p.UserID, &p.Content, &p.ImagePath, &p.Privacy, &p.CreatedAt,
				&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.ID = p.UserID
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			p.Author = &u
			p.LikeCount, p.DislikeCount, p.MyReaction = PostLikeCounts(db, p.ID, viewerID)
			_ = db.QueryRow(`SELECT COUNT(*) FROM comments WHERE post_id = ?`, p.ID).Scan(&p.CommentCount)
			posts = append(posts, p)
		}

		utils.JSONResponse(w, http.StatusOK, posts)
	}
}

func GetPost(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := utils.SlugID(r, "/api/posts/")
		if id == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing post id")
			return
		}

		var p models.Post
		var u models.PublicUser
		var nickname, avatarPath sql.NullString
		err := db.QueryRow(`
			SELECT p.id, p.user_id, p.content, p.image_path, p.privacy, p.created_at,
			       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM posts p
			JOIN users u ON u.id = p.user_id
			WHERE p.id = ?
		`, id).Scan(&p.ID, &p.UserID, &p.Content, &p.ImagePath, &p.Privacy, &p.CreatedAt,
			&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "post not found")
			return
		}
		u.ID = p.UserID
		u.Nickname = nickname.String
		u.AvatarPath = avatarPath.String
		p.Author = &u

		if !canViewPost(db, &p, getCurrentUser(r)) {
			utils.JSONError(w, http.StatusForbidden, "not allowed to view this post")
			return
		}

		utils.JSONResponse(w, http.StatusOK, p)
	}
}

func CreateComment(db *sql.DB) http.HandlerFunc {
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

		postID := utils.SlugID(r, "/api/posts/")
		if postID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing post id")
			return
		}

		var post models.Post
		err := db.QueryRow(`SELECT id, user_id, privacy FROM posts WHERE id = ?`, postID).Scan(&post.ID, &post.UserID, &post.Privacy)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "post not found")
			return
		}
		if !canViewPost(db, &post, current) {
			utils.JSONError(w, http.StatusForbidden, "not allowed to comment")
			return
		}

		if err := r.ParseMultipartForm(10 << 20); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid form")
			return
		}

		content := strings.TrimSpace(r.FormValue("content"))
		parentID := strings.TrimSpace(r.FormValue("parent_id"))
		imagePath, err := saveUploadedImage(r, "image")
		if err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid image type (only JPEG, PNG, GIF allowed)")
			return
		}

		if content == "" && imagePath == "" {
			utils.JSONError(w, http.StatusBadRequest, "comment must have content or an image")
			return
		}
		if len(content) > 2000 {
			utils.JSONError(w, http.StatusBadRequest, "comment must be 2000 characters or less")
			return
		}

		if parentID != "" {
			var exists bool
			_ = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM comments WHERE id = ? AND post_id = ?)`, parentID, postID).Scan(&exists)
			if !exists {
				utils.JSONError(w, http.StatusBadRequest, "parent comment not found")
				return
			}
		}

		id := utils.GenerateID()
		var createdAt time.Time
		var parentVal interface{} = nil
		if parentID != "" {
			parentVal = parentID
		}
		err = db.QueryRow(`INSERT INTO comments (id, post_id, user_id, content, image_path, parent_id) VALUES (?, ?, ?, ?, ?, ?) RETURNING created_at`,
			id, postID, current.ID, content, imagePath, parentVal).Scan(&createdAt)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to create comment")
			return
		}

		var postOwnerID string
		_ = db.QueryRow(`SELECT user_id FROM posts WHERE id = ?`, postID).Scan(&postOwnerID)
		if postOwnerID != "" && postOwnerID != current.ID {
			createNotification(db, postOwnerID, "comment", postID, current.FirstName+" "+current.LastName+" commented on your post")
		}
		if parentID != "" {
			var parentOwnerID string
			_ = db.QueryRow(`SELECT user_id FROM comments WHERE id = ?`, parentID).Scan(&parentOwnerID)
			if parentOwnerID != "" && parentOwnerID != current.ID && parentOwnerID != postOwnerID {
				createNotification(db, parentOwnerID, "reply", id, current.FirstName+" "+current.LastName+" replied to your comment")
			}
		}

		newComment := models.Comment{ID: id, PostID: postID, UserID: current.ID, ParentID: parentID, Content: content, ImagePath: imagePath, CreatedAt: createdAt, Author: toPublicUser(current)}
		pushBroadcast("comment", newComment)
		utils.JSONResponse(w, http.StatusCreated, newComment)
	}
}

func GetComments(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		current := getCurrentUser(r)
		viewerID := ""
		if current != nil {
			viewerID = current.ID
		}

		postID := utils.SlugID(r, "/api/posts/")
		if postID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing post id")
			return
		}

		var post models.Post
		err := db.QueryRow(`SELECT id, user_id, privacy FROM posts WHERE id = ?`, postID).Scan(&post.ID, &post.UserID, &post.Privacy)
		if err != nil {
			utils.JSONError(w, http.StatusNotFound, "post not found")
			return
		}
		if !canViewPost(db, &post, current) {
			utils.JSONError(w, http.StatusForbidden, "not allowed")
			return
		}

		rows, err := db.Query(`
			SELECT c.id, c.user_id, c.content, c.image_path, c.created_at, c.parent_id,
			       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
			FROM comments c
			JOIN users u ON u.id = c.user_id
			WHERE c.post_id = ?
			ORDER BY c.created_at ASC
		`, postID)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to get comments")
			return
		}
		defer rows.Close()

		all := []models.Comment{}
		for rows.Next() {
			var c models.Comment
			var u models.PublicUser
			var nickname, avatarPath, parentID sql.NullString
			_ = rows.Scan(&c.ID, &c.UserID, &c.Content, &c.ImagePath, &c.CreatedAt, &parentID,
				&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
			u.ID = c.UserID
			u.Nickname = nickname.String
			u.AvatarPath = avatarPath.String
			c.Author = &u
			c.ParentID = parentID.String
			c.LikeCount, c.DislikeCount, c.MyReaction = CommentLikeCounts(db, c.ID, viewerID)
			all = append(all, c)
		}

		byParent := map[string][]models.Comment{}
		for _, c := range all {
			byParent[c.ParentID] = append(byParent[c.ParentID], c)
		}
		topLevel := byParent[""]
		for i := range topLevel {
			topLevel[i].Replies = byParent[topLevel[i].ID]
		}

		utils.JSONResponse(w, http.StatusOK, topLevel)
	}
}

func canViewPost(db *sql.DB, post *models.Post, viewer *models.User) bool {
	if post.Privacy == "public" {
		return true
	}
	if viewer == nil {
		return false
	}
	if post.UserID == viewer.ID {
		return true
	}
	if post.Privacy == "almost_private" {
		return checkFollowAccepted(db, viewer.ID, post.UserID)
	}
	if post.Privacy == "private" {
		var exists bool
		_ = db.QueryRow(`SELECT EXISTS(SELECT 1 FROM post_visibility WHERE post_id = ? AND user_id = ?)`, post.ID, viewer.ID).Scan(&exists)
		return exists
	}
	return false
}

func visiblePostsForUser(db *sql.DB, userID, viewerID string) ([]models.Post, error) {
	query := `
		SELECT p.id, p.user_id, p.content, p.image_path, p.privacy, p.created_at,
		       u.email, u.first_name, u.last_name, u.nickname, u.avatar_path
		FROM posts p
		JOIN users u ON u.id = p.user_id
		WHERE p.group_id IS NULL AND p.user_id = ?
	`
	args := []interface{}{userID}

	if viewerID == userID {
		// Owner sees all their own posts
	} else if viewerID != "" {
		query += ` AND (p.privacy = 'public' OR (
			p.privacy = 'almost_private' AND EXISTS (
				SELECT 1 FROM followers WHERE follower_id = ? AND followed_id = ? AND status = 'accepted'
			)
		) OR (
			p.privacy = 'private' AND EXISTS (
				SELECT 1 FROM post_visibility WHERE post_id = p.id AND user_id = ?
			)
		))`
		args = append(args, viewerID, userID, viewerID)
	} else {
		query += ` AND p.privacy = 'public'`
	}
	query += ` ORDER BY p.created_at DESC`

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	posts := []models.Post{}
	for rows.Next() {
		var p models.Post
		var u models.PublicUser
		var nickname, avatarPath sql.NullString
		_ = rows.Scan(&p.ID, &p.UserID, &p.Content, &p.ImagePath, &p.Privacy, &p.CreatedAt,
			&u.Email, &u.FirstName, &u.LastName, &nickname, &avatarPath)
		u.ID = p.UserID
		u.Nickname = nickname.String
		u.AvatarPath = avatarPath.String
		p.Author = &u
		p.LikeCount, p.DislikeCount, p.MyReaction = PostLikeCounts(db, p.ID, viewerID)
		_ = db.QueryRow(`SELECT COUNT(*) FROM comments WHERE post_id = ?`, p.ID).Scan(&p.CommentCount)
		posts = append(posts, p)
	}
	return posts, nil
}

func saveUploadedImage(r *http.Request, field string) (string, error) {
	file, header, err := r.FormFile(field)
	if err != nil {
		return "", nil // no image is fine
	}
	defer file.Close()

	ext := strings.ToLower(filepath.Ext(header.Filename))
	if ext != ".jpg" && ext != ".jpeg" && ext != ".png" && ext != ".gif" {
		return "", fmt.Errorf("invalid image type")
	}

	if header.Size > 10<<20 {
		return "", fmt.Errorf("image too large")
	}

	id := utils.GenerateID()
	path := id + ext
	fullPath := filepath.Join("uploads", path)
	if err := saveFile(file, fullPath); err != nil {
		return "", err
	}
	return path, nil
}
