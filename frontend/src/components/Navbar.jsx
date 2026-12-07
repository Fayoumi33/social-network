import { useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useAuth } from "../context/AuthContext";
import { useTheme } from "../context/ThemeContext";
import NotificationBell from "./NotificationBell";

export default function Navbar() {
  const { user, logout } = useAuth();
  const { theme, setTheme, THEMES } = useTheme();
  const navigate = useNavigate();
  const [showThemes, setShowThemes] = useState(false);

  const handleLogout = async () => {
    await logout();
    navigate("/login");
  };

  return (
    <header className="navbar">
      <Link to="/" className="brand">SocialNet</Link>
      <nav>
        {user ? (
          <>
            <Link to="/">Home</Link>
            <Link to="/posts">Posts</Link>
            <Link to="/groups">Groups</Link>
            <Link to="/chat">Chat</Link>
            <Link to="/profile">Profile</Link>
            <NotificationBell />
            <div className="theme-picker">
              <button
                className="notif-btn"
                onClick={() => setShowThemes((v) => !v)}
                title="Change theme"
              >
                <svg viewBox="0 0 24 24" width="20" height="20" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
                  <circle cx="12" cy="12" r="5" />
                  <line x1="12" y1="1" x2="12" y2="3" />
                  <line x1="12" y1="21" x2="12" y2="23" />
                  <line x1="4.22" y1="4.22" x2="5.64" y2="5.64" />
                  <line x1="18.36" y1="18.36" x2="19.78" y2="19.78" />
                  <line x1="1" y1="12" x2="3" y2="12" />
                  <line x1="21" y1="12" x2="23" y2="12" />
                  <line x1="4.22" y1="19.78" x2="5.64" y2="18.36" />
                  <line x1="18.36" y1="5.64" x2="19.78" y2="4.22" />
                </svg>
              </button>
              {showThemes && (
                <>
                  <div style={{ position: "fixed", inset: 0, zIndex: 199 }} onClick={() => setShowThemes(false)} />
                  <div className="theme-menu">
                    {THEMES.map((t) => (
                      <button
                        key={t.id}
                        className={`theme-option ${theme === t.id ? "active" : ""}`}
                        onClick={() => { setTheme(t.id); setShowThemes(false); }}
                      >
                        <span className="theme-dot" style={{ background: t.color }} />
                        {t.label}
                      </button>
                    ))}
                  </div>
                </>
              )}
            </div>
            <button className="secondary" onClick={handleLogout} style={{ marginLeft: "0.25rem" }}>Logout</button>
          </>
        ) : (
          <>
            <Link to="/login">Login</Link>
            <Link to="/register">Register</Link>
          </>
        )}
      </nav>
    </header>
  );
}
