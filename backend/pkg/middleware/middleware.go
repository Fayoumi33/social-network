package middleware

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"backend/pkg/models"
	"backend/pkg/utils"
)

type contextKey string

const UserContextKey contextKey = "user"

// SessionMiddleware validates the session cookie and injects the user into context.
func SessionMiddleware(db *sql.DB) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			cookie, err := r.Cookie("session_id")
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}

			var user models.User
			var expiresAt time.Time
			var nickname, aboutMe, avatarPath sql.NullString
			err = db.QueryRow(`
				SELECT s.user_id, s.expires_at, u.id, u.email, u.password_hash, u.first_name, u.last_name, u.dob, u.nickname, u.about_me, u.avatar_path, u.is_public, u.created_at
				FROM sessions s
				JOIN users u ON u.id = s.user_id
				WHERE s.id = ? AND s.expires_at > ?
			`, cookie.Value, time.Now().UTC()).Scan(
				&user.ID, &expiresAt, &user.ID, &user.Email, &user.PasswordHash, &user.FirstName, &user.LastName, &user.DOB, &nickname, &aboutMe, &avatarPath, &user.IsPublic, &user.CreatedAt,
			)
			if err != nil {
				next.ServeHTTP(w, r)
				return
			}
			user.Nickname = nickname.String
			user.AboutMe = aboutMe.String
			user.AvatarPath = avatarPath.String

			ctx := context.WithValue(r.Context(), UserContextKey, &user)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func GetUser(r *http.Request) *models.User {
	u, _ := r.Context().Value(UserContextKey).(*models.User)
	return u
}

func RequireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if GetUser(r) == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next(w, r)
	}
}

func CORS(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin == "" {
			origin = "*"
		}
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusOK)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func Chain(h http.HandlerFunc, middlewares ...func(http.Handler) http.Handler) http.HandlerFunc {
	handler := http.Handler(h)
	for i := len(middlewares) - 1; i >= 0; i-- {
		handler = middlewares[i](handler)
	}
	return handler.ServeHTTP
}

