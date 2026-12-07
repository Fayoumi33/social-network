import { createContext, useContext, useEffect, useState } from "react";
import { apiFetch, apiPost } from "../api/client";

const AuthContext = createContext(null);

export function AuthProvider({ children }) {
  const [user, setUser] = useState(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    apiFetch("/api/me")
      .then(setUser)
      .catch(() => setUser(null))
      .finally(() => setLoading(false));
  }, []);

  const login = async (email, password) => {
    const u = await apiPost("/api/login", { email, password });
    setUser(u);
    return u;
  };

  const register = async (formData) => {
    const u = await apiPost("/api/register", formData);
    setUser(u);
    return u;
  };

  const logout = async () => {
    await apiPost("/api/logout");
    setUser(null);
  };

  const refresh = async () => {
    try {
      const u = await apiFetch("/api/me");
      setUser(u);
    } catch {
      setUser(null);
    }
  };

  return (
    <AuthContext.Provider value={{ user, loading, login, register, logout, refresh }}>
      {children}
    </AuthContext.Provider>
  );
}

export function useAuth() {
  return useContext(AuthContext);
}
