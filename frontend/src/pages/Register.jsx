import { useState, useRef } from "react";
import { useNavigate, Link } from "react-router-dom";
import { useAuth } from "../context/AuthContext";

function validateEmail(email) {
  if (!email) return "Email is required";
  if (/\s/.test(email)) return "Email cannot contain spaces";
  if (email.length > 254) return "Email must be 254 characters or less";
  const local = email.split("@")[0];
  if (local.length > 64) return "The part before @ must be 64 characters or less";
  if (!/^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$/.test(email))
    return "Invalid email format";
  return "";
}

function validatePassword(pw) {
  if (!pw) return "Password is required";
  if (/\s/.test(pw)) return "Password cannot contain spaces";
  if (pw.length < 8) return "Password must be at least 8 characters";
  if (pw.length > 72) return "Password must be 72 characters or less";
  if (/[^\x20-\x7E]/.test(pw)) return "Password can only contain English letters, digits, and symbols";
  if (!/[A-Z]/.test(pw)) return "Must contain at least one uppercase letter";
  if (!/[a-z]/.test(pw)) return "Must contain at least one lowercase letter";
  if (!/[0-9]/.test(pw)) return "Must contain at least one digit";
  if (!/[^a-zA-Z0-9]/.test(pw)) return "Must contain at least one special character";
  return "";
}

function validateName(name, field) {
  const value = name.trim();
  if (!value) return `${field} is required`;
  if (value.length < 2) return `${field} must be at least 2 characters`;
  if (value.length > 50) return `${field} must be 50 characters or less`;
  if (/\s/.test(value)) return `${field} cannot contain spaces`;
  if (/[^a-zA-Z'-]/.test(value))
    return `${field} can only contain English letters, hyphens, and apostrophes`;
  return "";
}

function validateNickname(value) {
  const nick = value.trim();
  if (!nick) return "";
  if (nick.length > 30) return "Nickname must be 30 characters or less";
  if (/\s/.test(nick)) return "Nickname cannot contain spaces";
  if (/[^a-zA-Z0-9._-]/.test(nick))
    return "Nickname can only contain English letters, digits, dots, hyphens, and underscores";
  return "";
}

function validateAboutMe(value) {
  const text = value.trim();
  if (text.length > 500) return "About me must be 500 characters or less";
  if (/[^\x20-\x7E\n\r\t]/.test(text)) return "About me can only contain English characters";
  return "";
}

function validateDOB(dob) {
  if (!dob) return "Date of birth is required";
  const date = new Date(dob);
  if (isNaN(date.getTime())) return "Invalid date";
  if (date > new Date()) return "Date of birth cannot be in the future";
  const now = new Date();
  let age = now.getFullYear() - date.getFullYear();
  const m = now.getMonth() - date.getMonth();
  if (m < 0 || (m === 0 && now.getDate() < date.getDate())) age--;
  if (age < 13) return "You must be at least 13 years old";
  if (age > 150) return "Invalid date of birth";
  return "";
}

export default function Register() {
  const [form, setForm] = useState({
    email: "", password: "", first_name: "", last_name: "",
    dob: "", nickname: "", about_me: "",
  });
  const [isPublic, setIsPublic] = useState(true);
  const [avatar, setAvatar] = useState(null);
  const [avatarPreview, setAvatarPreview] = useState(null);
  const [errors, setErrors] = useState({});
  const [serverError, setServerError] = useState("");
  const [touched, setTouched] = useState({});
  const { register } = useAuth();
  const navigate = useNavigate();
  const fileRef = useRef(null);

  // These fields must never contain spaces — block them as the user types.
  const NO_SPACE_FIELDS = ["email", "password", "first_name", "last_name"];

  const change = (field) => (e) => {
    let val = e.target.value;
    if (NO_SPACE_FIELDS.includes(field)) val = val.replace(/\s/g, "");
    setForm((prev) => ({ ...prev, [field]: val }));
    if (touched[field]) {
      setErrors((prev) => ({ ...prev, [field]: getFieldError(field, val) }));
    }
  };

  const blur = (field) => () => {
    setTouched((prev) => ({ ...prev, [field]: true }));
    setErrors((prev) => ({ ...prev, [field]: getFieldError(field, form[field]) }));
  };

  function getFieldError(field, value) {
    switch (field) {
      case "email": return validateEmail(value);
      case "password": return validatePassword(value);
      case "first_name": return validateName(value, "First name");
      case "last_name": return validateName(value, "Last name");
      case "dob": return validateDOB(value);
      case "nickname": return validateNickname(value);
      case "about_me": return validateAboutMe(value);
      default: return "";
    }
  }

  const validateAll = () => {
    const newErrors = {};
    for (const field of Object.keys(form)) {
      newErrors[field] = getFieldError(field, form[field]);
    }
    setErrors(newErrors);
    setTouched({ email: true, password: true, first_name: true, last_name: true, dob: true, nickname: true, about_me: true });
    return !Object.values(newErrors).some((e) => e);
  };

  const handleAvatar = (e) => {
    const file = e.target.files[0];
    if (file) {
      setAvatar(file);
      setAvatarPreview(URL.createObjectURL(file));
    }
  };

  const removeAvatar = () => {
    setAvatar(null);
    setAvatarPreview(null);
    if (fileRef.current) fileRef.current.value = "";
  };

  const submit = async (e) => {
    e.preventDefault();
    setServerError("");
    if (!validateAll()) return;
    try {
      const data = new FormData();
      Object.entries(form).forEach(([k, v]) => data.append(k, v));
      data.append("is_public", isPublic ? "true" : "false");
      if (avatar) data.append("avatar", avatar);
      await register(data);
      navigate("/");
    } catch (err) {
      setServerError(err.data?.error || err.message || "Registration failed");
    }
  };

  const fieldStyle = (field) => ({
    borderColor: touched[field] && errors[field] ? "var(--danger)" : undefined,
  });

  return (
    <div className="auth-page card">
      <h2>Create Account</h2>
      {serverError && <p className="error">{serverError}</p>}
      <form onSubmit={submit} noValidate>
        <label>Email *</label>
        <input type="email" maxLength={254} value={form.email} onChange={change("email")} onBlur={blur("email")} style={fieldStyle("email")} placeholder="example@email.com" />
        {touched.email && errors.email && <p className="field-error">{errors.email}</p>}

        <label>Password *</label>
        <input type="password" value={form.password} onChange={change("password")} onBlur={blur("password")} style={fieldStyle("password")} placeholder="Min 8 chars, upper, lower, digit, special" />
        {touched.password && errors.password && <p className="field-error">{errors.password}</p>}

        <div style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: "0.75rem" }}>
          <div>
            <label>First Name *</label>
            <input value={form.first_name} onChange={change("first_name")} onBlur={blur("first_name")} style={fieldStyle("first_name")} placeholder="John" />
            {touched.first_name && errors.first_name && <p className="field-error">{errors.first_name}</p>}
          </div>
          <div>
            <label>Last Name *</label>
            <input value={form.last_name} onChange={change("last_name")} onBlur={blur("last_name")} style={fieldStyle("last_name")} placeholder="Doe" />
            {touched.last_name && errors.last_name && <p className="field-error">{errors.last_name}</p>}
          </div>
        </div>

        <label>Date of Birth *</label>
        <input type="date" value={form.dob} onChange={change("dob")} onBlur={blur("dob")} style={fieldStyle("dob")} max={new Date().toISOString().split("T")[0]} />
        {touched.dob && errors.dob && <p className="field-error">{errors.dob}</p>}

        <label>Profile Visibility</label>
        <div style={{ display: "flex", gap: "0.5rem", marginTop: "0.25rem" }}>
          <button type="button" className={isPublic ? "" : "secondary"} style={{ flex: 1, padding: "0.5rem" }} onClick={() => setIsPublic(true)}>
            Public
          </button>
          <button type="button" className={!isPublic ? "" : "secondary"} style={{ flex: 1, padding: "0.5rem" }} onClick={() => setIsPublic(false)}>
            Private
          </button>
        </div>
        <p className="meta" style={{ marginTop: "0.3rem" }}>
          {isPublic ? "Everyone can see your profile and posts" : "Only followers you approve can see your content"}
        </p>

        <label>Nickname <span style={{ color: "var(--muted)", fontWeight: 400 }}>(optional)</span></label>
        <input value={form.nickname} onChange={change("nickname")} onBlur={blur("nickname")} style={fieldStyle("nickname")} placeholder="Max 30 characters" />
        {touched.nickname && errors.nickname && <p className="field-error">{errors.nickname}</p>}

        <label>About Me <span style={{ color: "var(--muted)", fontWeight: 400 }}>(optional)</span></label>
        <textarea value={form.about_me} onChange={change("about_me")} onBlur={blur("about_me")} style={fieldStyle("about_me")} placeholder="Tell us about yourself (max 500 chars)" />
        {touched.about_me && errors.about_me && <p className="field-error">{errors.about_me}</p>}
        {form.about_me && (
          <p style={{ textAlign: "right", fontSize: "0.8rem", color: form.about_me.length > 500 ? "var(--danger)" : "var(--muted)", margin: "0.2rem 0 0" }}>
            {form.about_me.length}/500
          </p>
        )}

        <label>Avatar <span style={{ color: "var(--muted)", fontWeight: 400 }}>(optional)</span></label>
        <div className="file-upload-area" onClick={() => fileRef.current?.click()}>
          {avatarPreview ? (
            <div style={{ display: "flex", alignItems: "center", gap: "0.75rem" }}>
              <img src={avatarPreview} alt="preview" style={{ width: 48, height: 48, borderRadius: "50%", objectFit: "cover" }} />
              <div>
                <p style={{ margin: 0, fontSize: "0.875rem", color: "var(--text)" }}>{avatar?.name}</p>
                <p style={{ margin: 0, fontSize: "0.75rem", color: "var(--muted)" }}>{(avatar?.size / 1024).toFixed(1)} KB</p>
              </div>
              <button type="button" className="secondary" style={{ marginLeft: "auto", padding: "0.2rem 0.5rem", fontSize: "0.78rem" }} onClick={(e) => { e.stopPropagation(); removeAvatar(); }}>
                Remove
              </button>
            </div>
          ) : (
            <div style={{ textAlign: "center", padding: "0.5rem" }}>
              <div style={{ fontSize: "1.5rem", marginBottom: "0.25rem" }}>
                <svg width="28" height="28" viewBox="0 0 24 24" fill="none" stroke="var(--muted)" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
                  <path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4" /><polyline points="17 8 12 3 7 8" /><line x1="12" y1="3" x2="12" y2="15" />
                </svg>
              </div>
              <p style={{ margin: 0, fontSize: "0.85rem", color: "var(--muted)" }}>Click to upload image</p>
              <p style={{ margin: 0, fontSize: "0.75rem", color: "var(--muted)" }}>JPEG, PNG or GIF</p>
            </div>
          )}
          <input ref={fileRef} type="file" accept="image/jpeg,image/png,image/gif" onChange={handleAvatar} style={{ display: "none" }} />
        </div>

        <button type="submit" style={{ marginTop: "1.25rem", width: "100%" }}>Create Account</button>
      </form>
      <p style={{ marginTop: "1rem", textAlign: "center" }}>Already have an account? <Link to="/login">Login</Link></p>
    </div>
  );
}
