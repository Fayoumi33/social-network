package handlers

import (
	"database/sql"
	"net/http"
	"regexp"
	"strings"
	"time"
	"unicode"

	"backend/pkg/models"
	"backend/pkg/utils"
)

func Register(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		if err := r.ParseMultipartForm(10 << 20); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid form data")
			return
		}

		email := strings.TrimSpace(r.FormValue("email"))
		password := r.FormValue("password")
		firstName := strings.TrimSpace(r.FormValue("first_name"))
		lastName := strings.TrimSpace(r.FormValue("last_name"))
		dob := strings.TrimSpace(r.FormValue("dob"))
		nickname := strings.TrimSpace(r.FormValue("nickname"))
		aboutMe := strings.TrimSpace(r.FormValue("about_me"))
		isPublic := r.FormValue("is_public") == "true"

		if email == "" || password == "" || firstName == "" || lastName == "" || dob == "" {
			utils.JSONError(w, http.StatusBadRequest, "missing required fields")
			return
		}

		if !isValidEmail(email) {
			utils.JSONError(w, http.StatusBadRequest, "invalid email format")
			return
		}

		if err := validatePassword(password); err != "" {
			utils.JSONError(w, http.StatusBadRequest, err)
			return
		}

		if err := validateName(firstName, "first name"); err != "" {
			utils.JSONError(w, http.StatusBadRequest, err)
			return
		}
		if err := validateName(lastName, "last name"); err != "" {
			utils.JSONError(w, http.StatusBadRequest, err)
			return
		}

		if err := validateDOB(dob); err != "" {
			utils.JSONError(w, http.StatusBadRequest, err)
			return
		}

		if err := validateNickname(nickname); err != "" {
			utils.JSONError(w, http.StatusBadRequest, err)
			return
		}

		if err := validateAboutMe(aboutMe); err != "" {
			utils.JSONError(w, http.StatusBadRequest, err)
			return
		}

		hash, err := utils.HashPassword(password)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to hash password")
			return
		}

		avatarPath, _ := saveUploadedImage(r, "avatar")

		id := utils.GenerateID()
		_, err = db.Exec(`
			INSERT INTO users (id, email, password_hash, first_name, last_name, dob, nickname, about_me, avatar_path, is_public)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, id, email, hash, firstName, lastName, dob, nickname, aboutMe, avatarPath, isPublic)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				utils.JSONError(w, http.StatusConflict, "email already registered")
				return
			}
			utils.JSONError(w, http.StatusInternalServerError, "failed to create user")
			return
		}

		sessionID := utils.GenerateID()
		expiresAt := utils.SessionExpiry()
		if _, err := db.Exec(`INSERT INTO sessions (id, user_id, expires_at) VALUES (?, ?, ?)`, sessionID, id, expiresAt); err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to create session")
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "session_id",
			Value:    sessionID,
			Path:     "/",
			Expires:  expiresAt,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})

		var user models.User
		var dbNickname, dbAboutMe, dbAvatarPath sql.NullString
		err = db.QueryRow(`
			SELECT id, email, first_name, last_name, dob, nickname, about_me, avatar_path, is_public, created_at
			FROM users WHERE id = ?
		`, id).Scan(&user.ID, &user.Email, &user.FirstName, &user.LastName, &user.DOB, &dbNickname, &dbAboutMe, &dbAvatarPath, &user.IsPublic, &user.CreatedAt)
		if err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to fetch user")
			return
		}
		user.Nickname = dbNickname.String
		user.AboutMe = dbAboutMe.String
		user.AvatarPath = dbAvatarPath.String
		utils.JSONResponse(w, http.StatusCreated, user)
	}
}

func Login(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		var req struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := utils.ParseJSON(r, &req); err != nil {
			utils.JSONError(w, http.StatusBadRequest, "invalid JSON")
			return
		}
		req.Email = strings.TrimSpace(req.Email)

		var user models.User
		var nickname, aboutMe, avatarPath sql.NullString
		err := db.QueryRow(`
			SELECT id, email, password_hash, first_name, last_name, dob, nickname, about_me, avatar_path, is_public, created_at
			FROM users WHERE email = ?
		`, req.Email).Scan(&user.ID, &user.Email, &user.PasswordHash, &user.FirstName, &user.LastName, &user.DOB, &nickname, &aboutMe, &avatarPath, &user.IsPublic, &user.CreatedAt)
		user.Nickname = nickname.String
		user.AboutMe = aboutMe.String
		user.AvatarPath = avatarPath.String
		if err != nil || !utils.CheckPassword(req.Password, user.PasswordHash) {
			utils.JSONError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}

		sessionID := utils.GenerateID()
		expiresAt := utils.SessionExpiry()
		if _, err := db.Exec(`INSERT INTO sessions (id, user_id, expires_at) VALUES (?, ?, ?)`, sessionID, user.ID, expiresAt); err != nil {
			utils.JSONError(w, http.StatusInternalServerError, "failed to create session")
			return
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "session_id",
			Value:    sessionID,
			Path:     "/",
			Expires:  expiresAt,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})

		utils.JSONResponse(w, http.StatusOK, user)
	}
}

func Logout(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			utils.JSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}

		cookie, err := r.Cookie("session_id")
		if err == nil {
			_, _ = db.Exec(`DELETE FROM sessions WHERE id = ?`, cookie.Value)
		}

		http.SetCookie(w, &http.Cookie{
			Name:     "session_id",
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		})

		utils.JSONResponse(w, http.StatusOK, map[string]string{"message": "logged out"})
	}
}

func Me() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user := getCurrentUser(r)
		if user == nil {
			utils.JSONError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		utils.JSONResponse(w, http.StatusOK, user)
	}
}

var emailRegex = regexp.MustCompile(`^[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}$`)

func isValidEmail(email string) bool {
	if strings.ContainsFunc(email, unicode.IsSpace) {
		return false
	}
	// RFC 5321 limits: 64 chars before the @, 254 for the whole address.
	local, _, found := strings.Cut(email, "@")
	if !found || len(local) > 64 || len(email) > 254 {
		return false
	}
	return emailRegex.MatchString(email)
}

func validatePassword(pw string) string {
	if strings.ContainsFunc(pw, unicode.IsSpace) {
		return "password cannot contain spaces"
	}
	if len(pw) < 8 {
		return "password must be at least 8 characters"
	}
	if len(pw) > 72 {
		return "password must be 72 characters or less"
	}
	var hasUpper, hasLower, hasDigit, hasSpecial bool
	for _, ch := range pw {
		if ch < 32 || ch > 126 {
			return "password can only contain English letters, digits, and symbols"
		}
		switch {
		case unicode.IsUpper(ch):
			hasUpper = true
		case unicode.IsLower(ch):
			hasLower = true
		case unicode.IsDigit(ch):
			hasDigit = true
		case unicode.IsPunct(ch) || unicode.IsSymbol(ch):
			hasSpecial = true
		}
	}
	if !hasUpper {
		return "password must contain at least one uppercase letter"
	}
	if !hasLower {
		return "password must contain at least one lowercase letter"
	}
	if !hasDigit {
		return "password must contain at least one digit"
	}
	if !hasSpecial {
		return "password must contain at least one special character"
	}
	return ""
}

func validateName(name, field string) string {
	if strings.ContainsFunc(name, unicode.IsSpace) {
		return field + " cannot contain spaces"
	}
	if len(name) < 2 {
		return field + " must be at least 2 characters"
	}
	if len(name) > 50 {
		return field + " must be 50 characters or less"
	}
	for _, ch := range name {
		if !isEnglishLetter(ch) && ch != '-' && ch != '\'' {
			return field + " can only contain English letters, hyphens, and apostrophes"
		}
	}
	return ""
}

func validateNickname(nickname string) string {
	if nickname == "" {
		return ""
	}
	if len(nickname) > 30 {
		return "nickname must be 30 characters or less"
	}
	for _, ch := range nickname {
		if unicode.IsSpace(ch) {
			return "nickname cannot contain spaces"
		}
		if !isEnglishLetter(ch) && !(ch >= '0' && ch <= '9') && ch != '_' && ch != '-' && ch != '.' {
			return "nickname can only contain English letters, digits, dots, hyphens, and underscores"
		}
	}
	return ""
}

func validateAboutMe(aboutMe string) string {
	if len(aboutMe) > 500 {
		return "about me must be 500 characters or less"
	}
	for _, ch := range aboutMe {
		if ch != '\n' && ch != '\r' && ch != '\t' && (ch < 32 || ch > 126) {
			return "about me can only contain English characters"
		}
	}
	return ""
}

func isEnglishLetter(ch rune) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func validateDOB(dob string) string {
	t, err := time.Parse("2006-01-02", dob)
	if err != nil {
		return "invalid date of birth format (use YYYY-MM-DD)"
	}
	now := time.Now()
	if t.After(now) {
		return "date of birth cannot be in the future"
	}
	age := now.Year() - t.Year()
	if now.YearDay() < t.YearDay() {
		age--
	}
	if age < 13 {
		return "you must be at least 13 years old"
	}
	if age > 150 {
		return "invalid date of birth"
	}
	return ""
}
