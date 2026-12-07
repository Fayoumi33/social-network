package router

import (
	"database/sql"
	"net/http"
	"strings"

	"backend/pkg/handlers"
	"backend/pkg/middleware"
	"backend/pkg/utils"
	"backend/pkg/websocket"
)

// New creates and returns the fully configured HTTP router.
func New(db *sql.DB, hub *websocket.Hub) http.Handler {
	sessionMW := middleware.SessionMiddleware(db)

	mux := http.NewServeMux()

	registerStatic(mux)
	registerAuthRoutes(mux, db, sessionMW)
	registerUserRoutes(mux, db, sessionMW)
	registerFollowerRoutes(mux, db, sessionMW)
	registerPostRoutes(mux, db, sessionMW)
	registerGroupRoutes(mux, db, sessionMW)
	registerEventRoutes(mux, db, sessionMW)
	registerNotificationRoutes(mux, db, sessionMW)
	registerChatRoutes(mux, db, hub, sessionMW)
	registerWebSocketRoute(mux, db, hub, sessionMW)

	return middleware.CORS(mux)
}

func registerStatic(mux *http.ServeMux) {
	mux.Handle("/uploads/", http.StripPrefix("/uploads/", http.FileServer(http.Dir("uploads"))))
}

func registerAuthRoutes(mux *http.ServeMux, db *sql.DB, sessionMW func(http.Handler) http.Handler) {
	mux.Handle("/api/register", handlers.Register(db))
	mux.Handle("/api/login", handlers.Login(db))
	mux.Handle("/api/logout", withAuth(sessionMW, handlers.Logout(db)))
	mux.Handle("/api/me", withAuth(sessionMW, handlers.Me()))
}

func registerUserRoutes(mux *http.ServeMux, db *sql.DB, sessionMW func(http.Handler) http.Handler) {
	mux.Handle("/api/users/search", withAuth(sessionMW, handlers.SearchUsers(db)))
	mux.Handle("/api/users/me/profile", withAuth(sessionMW, handlers.UpdateProfile(db)))
	mux.Handle("/api/users/me/privacy", withAuth(sessionMW, handlers.UpdatePrivacy(db)))
	mux.Handle("/api/users/me/password", withAuth(sessionMW, handlers.ChangePassword(db)))
	mux.Handle("/api/users/me/avatar", withAuth(sessionMW, handlers.ChangeAvatar(db)))
	mux.Handle("/api/users/", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/followers"):
			handlers.GetFollowers(db)(w, r)
		case strings.HasSuffix(path, "/following"):
			handlers.GetFollowing(db)(w, r)
		case strings.HasSuffix(path, "/posts"):
			handlers.GetUserPosts(db)(w, r)
		case strings.HasSuffix(path, "/follow"):
			handlers.FollowUser(db)(w, r)
		case strings.HasSuffix(path, "/unfollow"):
			handlers.UnfollowUser(db)(w, r)
		case strings.HasSuffix(path, "/follow-status"):
			handlers.FollowStatus(db)(w, r)
		default:
			handlers.GetProfile(db)(w, r)
		}
	})))
}

func registerFollowerRoutes(mux *http.ServeMux, db *sql.DB, sessionMW func(http.Handler) http.Handler) {
	mux.Handle("/api/followers/", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/accept") {
			handlers.AcceptFollow(db)(w, r)
		} else {
			handlers.DeclineFollow(db)(w, r)
		}
	})))
}

func registerPostRoutes(mux *http.ServeMux, db *sql.DB, sessionMW func(http.Handler) http.Handler) {
	mux.Handle("/api/posts", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handlers.CreatePost(db)(w, r)
		} else {
			handlers.GetFeed(db)(w, r)
		}
	})))

	mux.Handle("/api/comments/", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasSuffix(path, "/react") {
			handlers.ReactComment(db)(w, r)
		} else if r.Method == http.MethodDelete {
			handlers.DeleteComment(db)(w, r)
		} else if r.Method == http.MethodPut {
			handlers.EditComment(db)(w, r)
		} else {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})))

	mux.Handle("/api/posts/", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		if strings.HasSuffix(path, "/react") {
			handlers.ReactPost(db)(w, r)
		} else if strings.HasSuffix(path, "/comments") {
			if r.Method == http.MethodPost {
				handlers.CreateComment(db)(w, r)
			} else {
				handlers.GetComments(db)(w, r)
			}
		} else if strings.HasSuffix(path, "/edit") {
			handlers.EditPost(db)(w, r)
		} else if strings.HasSuffix(path, "/delete") {
			handlers.DeletePost(db)(w, r)
		} else {
			if r.Method == http.MethodPost {
				handlers.CreatePost(db)(w, r)
			} else if r.Method == http.MethodDelete {
				handlers.DeletePost(db)(w, r)
			} else if r.Method == http.MethodPut {
				handlers.EditPost(db)(w, r)
			} else {
				handlers.GetPost(db)(w, r)
			}
		}
	})))
}

func registerGroupRoutes(mux *http.ServeMux, db *sql.DB, sessionMW func(http.Handler) http.Handler) {
	mux.Handle("/api/groups", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handlers.CreateGroup(db)(w, r)
		} else {
			handlers.ListGroups(db)(w, r)
		}
	})))

	mux.Handle("/api/groups/", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path := r.URL.Path
		switch {
		case strings.HasSuffix(path, "/image"):
			handlers.UpdateGroupImage(db)(w, r)
		case strings.HasSuffix(path, "/pending-invites"):
			handlers.GetPendingInvitations(db)(w, r)
		case strings.HasSuffix(path, "/requests"):
			handlers.GetGroupRequests(db)(w, r)
		case strings.HasSuffix(path, "/invite"):
			handlers.InviteToGroup(db)(w, r)
		case strings.HasSuffix(path, "/request-status"):
			handlers.GroupRequestStatus(db)(w, r)
		case strings.HasSuffix(path, "/join"):
			if r.Method == http.MethodDelete {
				handlers.CancelJoinRequest(db)(w, r)
			} else {
				handlers.JoinGroup(db)(w, r)
			}
		case strings.HasSuffix(path, "/members"):
			handlers.GetGroupMembers(db)(w, r)
		case strings.HasSuffix(path, "/events"):
			if r.Method == http.MethodPost {
				handlers.CreateEvent(db)(w, r)
			} else {
				handlers.GetEvents(db)(w, r)
			}
		case strings.HasSuffix(path, "/posts"):
			if r.Method == http.MethodPost {
				handlers.CreateGroupPost(db)(w, r)
			} else {
				handlers.GetGroupPosts(db)(w, r)
			}
		default:
			if r.Method == http.MethodPost {
				handlers.CreateGroup(db)(w, r)
			} else {
				handlers.GetGroup(db)(w, r)
			}
		}
	})))

	mux.Handle("/api/group-invitations/", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/accept") {
			handlers.AcceptGroupInvitation(db)(w, r)
		} else if strings.HasSuffix(r.URL.Path, "/decline") {
			handlers.DeclineGroupInvitation(db)(w, r)
		} else if r.Method == http.MethodDelete {
			handlers.CancelInvitation(db)(w, r)
		} else {
			handlers.DeclineGroupInvitation(db)(w, r)
		}
	})))

	mux.Handle("/api/group-requests/", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/accept") {
			handlers.AcceptGroupRequest(db)(w, r)
		} else {
			handlers.DeclineGroupRequest(db)(w, r)
		}
	})))
}

func registerEventRoutes(mux *http.ServeMux, db *sql.DB, sessionMW func(http.Handler) http.Handler) {
	mux.Handle("/api/events/", withAuth(sessionMW, handlers.RespondEvent(db)))
}

func registerNotificationRoutes(mux *http.ServeMux, db *sql.DB, sessionMW func(http.Handler) http.Handler) {
	mux.Handle("/api/notifications", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodDelete {
			handlers.ClearNotifications(db).ServeHTTP(w, r)
		} else {
			handlers.GetNotifications(db).ServeHTTP(w, r)
		}
	})))
	mux.Handle("/api/notifications/", withAuth(sessionMW, handlers.MarkNotificationRead(db)))
}

func registerChatRoutes(mux *http.ServeMux, db *sql.DB, hub *websocket.Hub, sessionMW func(http.Handler) http.Handler) {
	mux.Handle("/api/chats", withAuth(sessionMW, handlers.GetConversations(db)))
	mux.Handle("/api/chats/group/", withAuth(sessionMW, handlers.GetGroupHistory(db)))
	mux.Handle("/api/chats/", withAuth(sessionMW, handlers.GetPrivateHistory(db)))
	mux.Handle("/api/messages/", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodPut:
			handlers.EditMessage(db, hub)(w, r)
		case http.MethodDelete:
			handlers.DeleteMessage(db, hub)(w, r)
		default:
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
	})))
}

func registerWebSocketRoute(mux *http.ServeMux, db *sql.DB, hub *websocket.Hub, sessionMW func(http.Handler) http.Handler) {
	mux.Handle("/api/ws", withAuth(sessionMW, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user := middleware.GetUser(r)
		if user == nil {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		hub.Handle(w, r, user.ID)
	})))
}

func withAuth(sessionMW func(http.Handler) http.Handler, h http.Handler) http.Handler {
	return sessionMW(h)
}
