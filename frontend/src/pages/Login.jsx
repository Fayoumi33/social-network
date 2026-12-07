import { useState } from "react";
import { useNavigate, Link } from "react-router-dom";
import { useAuth } from "../context/AuthContext";

export default function Login() {
  const [email, setEmail] = useState("");
  const [password, setPassword] = useState("");
  const [error, setError] = useState("");
  const { login } = useAuth();
  const navigate = useNavigate();

  const submit = async (e) => {
    e.preventDefault();
    setError("");
    try {
      await login(email, password);
      navigate("/");
    } catch (err) {
      setError(err.message || "Login failed");
    }
  };

  return (
    <div className="auth-page card">
      <h2>Login</h2>
      {error && <p className="error">{error}</p>}
      <form onSubmit={submit}>
        <label>Email</label>
        <input type="email" value={email} onChange={(e) => setEmail(e.target.value.replace(/\s/g, ""))} required />
        <label>Password</label>
        <input type="password" value={password} onChange={(e) => setPassword(e.target.value.replace(/\s/g, ""))} required />
        <button type="submit" style={{ marginTop: "1rem", width: "100%" }}>Login</button>
      </form>
      <p style={{ marginTop: "1rem" }}>No account? <Link to="/register">Register</Link></p>
    </div>
  );
}
