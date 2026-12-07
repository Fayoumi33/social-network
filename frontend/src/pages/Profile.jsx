import { useCallback, useEffect, useState } from "react";
import { useParams, useNavigate } from "react-router-dom";
import { useAuth } from "../context/AuthContext";
import { apiFetch, apiPost, apiPut, apiDelete } from "../api/client";
import PostCard from "../components/PostCard";
import Avatar, { avatarSrc } from "../components/Avatar";
import FileUpload from "../components/FileUpload";
import useLivePosts from "../hooks/useLivePosts";

function validateName(name, field) {
  if (!name) return `${field} is required`;
  if (/\s/.test(name)) return `${field} cannot contain spaces`;
  if (name.length < 2) return `${field} must be at least 2 characters`;
  if (name.length > 50) return `${field} must be 50 characters or less`;
  if (/[^a-zA-Z'-]/.test(name))
    return `${field} can only contain English letters, hyphens, and apostrophes`;
  return "";
}

function validatePassword(pw) {
  if (!pw) return "Password is required";
  if (/\s/.test(pw)) return "Password cannot contain spaces";
  if (pw.length < 8) return "Must be at least 8 characters";
  if (pw.length > 72) return "Must be 72 characters or less";
  if (!/[A-Z]/.test(pw)) return "Must contain an uppercase letter";
  if (!/[a-z]/.test(pw)) return "Must contain a lowercase letter";
  if (!/[0-9]/.test(pw)) return "Must contain a digit";
  if (!/[^a-zA-Z0-9]/.test(pw)) return "Must contain a special character";
  return "";
}

export default function Profile() {
  const { id } = useParams();
  const { user, refresh } = useAuth();
  const navigate = useNavigate();
  const [profile, setProfile] = useState(null);
  const [posts, setPosts] = useState([]);
  const [followers, setFollowers] = useState([]);
  const [following, setFollowing] = useState([]);
  const [followStatus, setFollowStatus] = useState("none");
  const [edit, setEdit] = useState(false);
  const [form, setForm] = useState({ first_name: "", last_name: "", nickname: "", about_me: "" });
  const [editError, setEditError] = useState("");
  const [error, setError] = useState("");

  const [showPwChange, setShowPwChange] = useState(false);
  const [pwForm, setPwForm] = useState({ old_password: "", new_password: "", confirm: "" });
  const [pwError, setPwError] = useState("");
  const [pwSuccess, setPwSuccess] = useState("");

  const [avatarFile, setAvatarFile] = useState(null);
  const [avatarError, setAvatarError] = useState("");
  const [showFollowers, setShowFollowers] = useState(true);
  const [showFollowing, setShowFollowing] = useState(true);

  const isMe = !id || id === user?.id;
  const profileId = isMe ? user?.id : id;

  const load = async () => {
    setError("");
    try {
      const [p, po, fl, fg] = await Promise.all([
        apiFetch(`/api/users/${profileId}`),
        apiFetch(`/api/users/${profileId}/posts`),
        apiFetch(`/api/users/${profileId}/followers`),
        apiFetch(`/api/users/${profileId}/following`),
      ]);
      setProfile(p);
      setPosts(po || []);
      setFollowers(fl || []);
      setFollowing(fg || []);
      setForm({ first_name: p.first_name, last_name: p.last_name, nickname: p.nickname || "", about_me: p.about_me || "" });
    } catch (err) {
      setError(err.message || "Failed to load profile");
    }
  };

  const loadFollowStatus = async () => {
    if (!user || isMe) return;
    try {
      const data = await apiFetch(`/api/users/${profileId}/follow-status`);
      setFollowStatus(data.status);
    } catch {
      setFollowStatus("none");
    }
  };

  useEffect(() => {
    if (profileId) {
      load();
      loadFollowStatus();
    }
  }, [profileId]);

  const onlyThisProfile = useCallback((p) => p.user_id === profileId, [profileId]);
  useLivePosts(setPosts, onlyThisProfile);

  const follow = async () => {
    const data = await apiPost(`/api/users/${profileId}/follow`);
    setFollowStatus(data.status);
    load();
  };

  const unfollow = async () => {
    await apiDelete(`/api/users/${profileId}/unfollow`);
    setFollowStatus("none");
    load();
  };

  const saveProfile = async (e) => {
    e.preventDefault();
    setEditError("");

    let err = validateName(form.first_name, "First name");
    if (err) { setEditError(err); return; }
    err = validateName(form.last_name, "Last name");
    if (err) { setEditError(err); return; }
    if (form.nickname && form.nickname.length > 30) { setEditError("Nickname must be 30 characters or less"); return; }
    if (form.about_me && form.about_me.length > 500) { setEditError("About me must be 500 characters or less"); return; }

    try {
      await apiPut("/api/users/me/profile", form);
      setEdit(false);
      setEditError("");
      refresh();
      load();
    } catch (err) {
      setEditError(err.data?.error || err.message);
    }
  };

  const togglePrivacy = async () => {
    await apiPut("/api/users/me/privacy", { is_public: !profile?.is_public });
    refresh();
    load();
  };

  const changePassword = async (e) => {
    e.preventDefault();
    setPwError("");
    setPwSuccess("");

    if (!pwForm.old_password) { setPwError("Current password is required"); return; }
    const err = validatePassword(pwForm.new_password);
    if (err) { setPwError(err); return; }
    if (pwForm.new_password !== pwForm.confirm) { setPwError("Passwords do not match"); return; }

    try {
      await apiPut("/api/users/me/password", {
        old_password: pwForm.old_password,
        new_password: pwForm.new_password,
      });
      setPwForm({ old_password: "", new_password: "", confirm: "" });
      setPwSuccess("Password changed successfully!");
      setPwError("");
    } catch (err) {
      setPwError(err.data?.error || err.message);
    }
  };

  const changeAvatar = async () => {
    setAvatarError("");
    if (!avatarFile) { setAvatarError("Select an image first"); return; }
    try {
      const form = new FormData();
      form.append("avatar", avatarFile);
      await apiPut("/api/users/me/avatar", form);
      setAvatarFile(null);
      setAvatarError("");
      refresh();
      load();
    } catch (err) {
      setAvatarError(err.data?.error || err.message);
    }
  };

  if (!user) return <p>Loading...</p>;
  if (error) return <p className="error">{error}</p>;
  if (!profile) return <p>Loading...</p>;

  const isPrivateToMe = !profile.is_public && !isMe && !profile.email;

  return (
    <div>
      <div className="card profile-header">
        <img
          src={avatarSrc(profile.avatar_path)}
          alt="avatar"
        />
        <div>
          <h2>{profile.first_name} {profile.last_name}</h2>
          {!isPrivateToMe && profile.nickname && <p className="meta">aka {profile.nickname}</p>}
          {!isPrivateToMe && profile.about_me && <p>{profile.about_me}</p>}
          <p className="meta">{profile.is_public ? "Public profile" : "Private profile"}</p>
          {isMe && (
            <div className="row" style={{ marginTop: "0.5rem", flexWrap: "wrap" }}>
              <button className="secondary" onClick={() => setEdit((v) => !v)}>Edit Profile</button>
              <button className="secondary" onClick={togglePrivacy}>
                Make {profile.is_public ? "Private" : "Public"}
              </button>
              <button className="secondary" onClick={() => setShowPwChange((v) => !v)}>Change Password</button>
            </div>
          )}
          {!isMe && (
            <div className="row" style={{ marginTop: "0.5rem" }}>
              {followStatus === "accepted" ? (
                <button className="secondary" onClick={unfollow}>Unfollow</button>
              ) : followStatus === "pending" ? (
                <button className="secondary" disabled>Request Pending</button>
              ) : (
                <button onClick={follow}>Follow</button>
              )}
              {!isPrivateToMe && <button onClick={() => navigate(`/chat/${profileId}`)}>Message</button>}
            </div>
          )}
        </div>
      </div>

      {isPrivateToMe && (
        <div className="card">
          <p>This profile is private. Follow this user to see their posts and activity.</p>
        </div>
      )}

      {isMe && (
        <div className="card">
          <h4>Change Avatar</h4>
          <div className="row">
            <FileUpload file={avatarFile} onChange={setAvatarFile} onRemove={() => setAvatarFile(null)} mini />
            <button onClick={changeAvatar}>Upload</button>
          </div>
          {avatarError && <p className="field-error">{avatarError}</p>}
        </div>
      )}

      {showPwChange && (
        <div className="card">
          <h3>Change Password</h3>
          <form onSubmit={changePassword}>
            <label>Current Password</label>
            <input type="password" value={pwForm.old_password} onChange={(e) => setPwForm({ ...pwForm, old_password: e.target.value.replace(/\s/g, "") })} />
            <label>New Password</label>
            <input type="password" value={pwForm.new_password} onChange={(e) => setPwForm({ ...pwForm, new_password: e.target.value.replace(/\s/g, "") })} placeholder="Min 8, upper, lower, digit, special" />
            <label>Confirm New Password</label>
            <input type="password" value={pwForm.confirm} onChange={(e) => setPwForm({ ...pwForm, confirm: e.target.value.replace(/\s/g, "") })} />
            {pwError && <p className="field-error">{pwError}</p>}
            {pwSuccess && <p style={{ color: "var(--success)", fontSize: "0.9rem" }}>{pwSuccess}</p>}
            <button type="submit" style={{ marginTop: "0.5rem" }}>Change Password</button>
          </form>
        </div>
      )}

      {edit && (
        <div className="card">
          <h3>Edit Profile</h3>
          <form onSubmit={saveProfile}>
            <label>First Name</label>
            <input value={form.first_name} onChange={(e) => setForm({ ...form, first_name: e.target.value.replace(/\s/g, "") })} />
            <label>Last Name</label>
            <input value={form.last_name} onChange={(e) => setForm({ ...form, last_name: e.target.value.replace(/\s/g, "") })} />
            <label>Nickname <span style={{ color: "var(--muted)", fontWeight: 400 }}>(max 30)</span></label>
            <input value={form.nickname} onChange={(e) => setForm({ ...form, nickname: e.target.value })} />
            <label>About Me <span style={{ color: "var(--muted)", fontWeight: 400 }}>(max 500)</span></label>
            <textarea value={form.about_me} onChange={(e) => setForm({ ...form, about_me: e.target.value })} />
            {form.about_me && <p style={{ textAlign: "right", fontSize: "0.8rem", color: form.about_me.length > 500 ? "var(--danger)" : "var(--muted)", margin: "0.2rem 0" }}>{form.about_me.length}/500</p>}
            {editError && <p className="field-error">{editError}</p>}
            <button type="submit" style={{ marginTop: "0.5rem" }}>Save</button>
          </form>
        </div>
      )}

      {!isPrivateToMe && (
        <>
          <div className="row" style={{ alignItems: "flex-start" }}>
            <div className="card" style={{ flex: 1 }}>
              <h4 style={{ cursor: "pointer" }} onClick={() => setShowFollowers((v) => !v)}>
                Followers ({followers.length}) <span style={{ fontSize: "0.75rem", color: "var(--muted)" }}>{showFollowers ? "▲" : "▼"}</span>
              </h4>
              {showFollowers && (
                <div style={{ maxHeight: 250, overflowY: "auto" }}>
                  {followers.length === 0 && <p className="meta">No followers yet</p>}
                  {followers.map((u) => (
                    <div key={u.id} className="follower-item" onClick={() => navigate(`/profile/${u.id}`)}>
                      <Avatar path={u.avatar_path} size={32} />
                      <div>
                        <div style={{ fontWeight: 600, fontSize: "0.9rem" }}>{u.first_name} {u.last_name}</div>
                        {u.nickname && <div className="meta">{u.nickname}</div>}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
            <div className="card" style={{ flex: 1 }}>
              <h4 style={{ cursor: "pointer" }} onClick={() => setShowFollowing((v) => !v)}>
                Following ({following.length}) <span style={{ fontSize: "0.75rem", color: "var(--muted)" }}>{showFollowing ? "▲" : "▼"}</span>
              </h4>
              {showFollowing && (
                <div style={{ maxHeight: 250, overflowY: "auto" }}>
                  {following.length === 0 && <p className="meta">Not following anyone</p>}
                  {following.map((u) => (
                    <div key={u.id} className="follower-item" onClick={() => navigate(`/profile/${u.id}`)}>
                      <Avatar path={u.avatar_path} size={32} />
                      <div>
                        <div style={{ fontWeight: 600, fontSize: "0.9rem" }}>{u.first_name} {u.last_name}</div>
                        {u.nickname && <div className="meta">{u.nickname}</div>}
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>

          <h3>Posts</h3>
          <div className="feed">
            {posts.map((p) => (
              <PostCard key={p.id} post={p} onRefresh={load} />
            ))}
            {posts.length === 0 && <p>No posts yet.</p>}
          </div>
        </>
      )}
    </div>
  );
}
