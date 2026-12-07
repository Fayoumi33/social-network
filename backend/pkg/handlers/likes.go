package handlers

import (
	"database/sql"
	"net/http"

	"backend/pkg/utils"
)

func ReactPost(db *sql.DB) http.HandlerFunc {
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

		var req struct {
			Type string `json:"type"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if req.Type != "like" && req.Type != "dislike" {
			utils.JSONError(w, http.StatusBadRequest, "type must be 'like' or 'dislike'")
			return
		}

		var existing string
		err := db.QueryRow(`SELECT type FROM post_likes WHERE post_id = ? AND user_id = ?`, postID, current.ID).Scan(&existing)
		status := req.Type
		if err == nil && existing == req.Type {
			_, _ = db.Exec(`DELETE FROM post_likes WHERE post_id = ? AND user_id = ?`, postID, current.ID)
			status = "removed"
		} else {
			_, err = db.Exec(`
				INSERT INTO post_likes (post_id, user_id, type) VALUES (?, ?, ?)
				ON CONFLICT(post_id, user_id) DO UPDATE SET type = excluded.type
			`, postID, current.ID, req.Type)
			if err != nil {
				utils.JSONError(w, http.StatusInternalServerError, "failed to react")
				return
			}

			var postOwnerID string
			_ = db.QueryRow(`SELECT user_id FROM posts WHERE id = ?`, postID).Scan(&postOwnerID)
			if postOwnerID != "" && postOwnerID != current.ID {
				label := "liked"
				if req.Type == "dislike" {
					label = "disliked"
				}
				createNotification(db, postOwnerID, "post_"+req.Type, postID, current.FirstName+" "+current.LastName+" "+label+" your post")
			}
		}

		likes, dislikes, myReaction := PostLikeCounts(db, postID, current.ID)
		pushBroadcast("post_reaction", map[string]interface{}{
			"post_id":       postID,
			"like_count":    likes,
			"dislike_count": dislikes,
		})

		utils.JSONResponse(w, http.StatusOK, map[string]interface{}{
			"status":        status,
			"like_count":    likes,
			"dislike_count": dislikes,
			"my_reaction":   myReaction,
		})
	}
}

func ReactComment(db *sql.DB) http.HandlerFunc {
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

		commentID := utils.SlugID(r, "/api/comments/")
		if commentID == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing comment id")
			return
		}

		var req struct {
			Type string `json:"type"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		if req.Type != "like" && req.Type != "dislike" {
			utils.JSONError(w, http.StatusBadRequest, "type must be 'like' or 'dislike'")
			return
		}

		var existing string
		err := db.QueryRow(`SELECT type FROM comment_likes WHERE comment_id = ? AND user_id = ?`, commentID, current.ID).Scan(&existing)
		status := req.Type
		if err == nil && existing == req.Type {
			_, _ = db.Exec(`DELETE FROM comment_likes WHERE comment_id = ? AND user_id = ?`, commentID, current.ID)
			status = "removed"
		} else {
			_, err = db.Exec(`
				INSERT INTO comment_likes (comment_id, user_id, type) VALUES (?, ?, ?)
				ON CONFLICT(comment_id, user_id) DO UPDATE SET type = excluded.type
			`, commentID, current.ID, req.Type)
			if err != nil {
				utils.JSONError(w, http.StatusInternalServerError, "failed to react")
				return
			}

			var commentOwnerID string
			_ = db.QueryRow(`SELECT user_id FROM comments WHERE id = ?`, commentID).Scan(&commentOwnerID)
			if commentOwnerID != "" && commentOwnerID != current.ID {
				label := "liked"
				if req.Type == "dislike" {
					label = "disliked"
				}
				createNotification(db, commentOwnerID, "comment_"+req.Type, commentID, current.FirstName+" "+current.LastName+" "+label+" your comment")
			}
		}

		var postID string
		_ = db.QueryRow(`SELECT post_id FROM comments WHERE id = ?`, commentID).Scan(&postID)

		likes, dislikes, myReaction := CommentLikeCounts(db, commentID, current.ID)
		pushBroadcast("comment_reaction", map[string]interface{}{
			"comment_id":    commentID,
			"post_id":       postID,
			"like_count":    likes,
			"dislike_count": dislikes,
		})

		utils.JSONResponse(w, http.StatusOK, map[string]interface{}{
			"status":        status,
			"like_count":    likes,
			"dislike_count": dislikes,
			"my_reaction":   myReaction,
		})
	}
}

func PostLikeCounts(db *sql.DB, postID, viewerID string) (likes int, dislikes int, myReaction string) {
	_ = db.QueryRow(`SELECT COUNT(*) FROM post_likes WHERE post_id = ? AND type = 'like'`, postID).Scan(&likes)
	_ = db.QueryRow(`SELECT COUNT(*) FROM post_likes WHERE post_id = ? AND type = 'dislike'`, postID).Scan(&dislikes)
	if viewerID != "" {
		_ = db.QueryRow(`SELECT type FROM post_likes WHERE post_id = ? AND user_id = ?`, postID, viewerID).Scan(&myReaction)
	}
	return
}

func CommentLikeCounts(db *sql.DB, commentID, viewerID string) (likes int, dislikes int, myReaction string) {
	_ = db.QueryRow(`SELECT COUNT(*) FROM comment_likes WHERE comment_id = ? AND type = 'like'`, commentID).Scan(&likes)
	_ = db.QueryRow(`SELECT COUNT(*) FROM comment_likes WHERE comment_id = ? AND type = 'dislike'`, commentID).Scan(&dislikes)
	if viewerID != "" {
		_ = db.QueryRow(`SELECT type FROM comment_likes WHERE comment_id = ? AND user_id = ?`, commentID, viewerID).Scan(&myReaction)
	}
	return
}
