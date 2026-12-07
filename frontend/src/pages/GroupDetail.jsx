import { useCallback, useEffect, useState, useRef } from "react";
import { useParams, useNavigate } from "react-router-dom";
import { apiFetch, apiPost, apiPut, apiDelete } from "../api/client";
import { useAuth } from "../context/AuthContext";
import { useWebSocket } from "../context/WebSocketContext";
import PostCard from "../components/PostCard";
import FileUpload from "../components/FileUpload";
import Avatar from "../components/Avatar";
import useLivePosts from "../hooks/useLivePosts";

const API_BASE = import.meta.env.VITE_API_URL || "http://localhost:8080";
const DEFAULT_GROUP = `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 200 120"><rect fill="#e2e8f0" width="200" height="120" rx="12"/><circle cx="70" cy="48" r="14" fill="#94a3b8"/><circle cx="100" cy="42" r="18" fill="#94a3b8"/><circle cx="130" cy="48" r="14" fill="#94a3b8"/><rect x="40" y="72" width="120" height="28" rx="14" fill="#94a3b8"/></svg>`)}`;
function groupImg(path) { return path ? `${API_BASE}/uploads/${path}` : DEFAULT_GROUP; }

export default function GroupDetail() {
  const { id } = useParams();
  const navigate = useNavigate();
  const { user } = useAuth();
  const [group, setGroup] = useState(null);
  const [posts, setPosts] = useState([]);
  const [members, setMembers] = useState([]);
  const [events, setEvents] = useState([]);
  const [postContent, setPostContent] = useState("");
  const [postImage, setPostImage] = useState(null);
  const [eventForm, setEventForm] = useState({ title: "", description: "", event_time: "" });
  const [postError, setPostError] = useState("");
  const [eventError, setEventError] = useState("");
  const [inviteError, setInviteError] = useState("");
  const [inviteSuccess, setInviteSuccess] = useState("");
  const [inviteSearch, setInviteSearch] = useState("");
  const [inviteResults, setInviteResults] = useState([]);
  const [pendingInvites, setPendingInvites] = useState([]);
  const [joinRequests, setJoinRequests] = useState([]);
  const [tab, setTab] = useState("posts");

  const load = async () => {
    try {
      const [g, p, m, e, pi, jr] = await Promise.all([
        apiFetch(`/api/groups/${id}`),
        apiFetch(`/api/groups/${id}/posts`).catch(() => []),
        apiFetch(`/api/groups/${id}/members`).catch(() => []),
        apiFetch(`/api/groups/${id}/events`).catch(() => []),
        apiFetch(`/api/groups/${id}/pending-invites`).catch(() => []),
        apiFetch(`/api/groups/${id}/requests`).catch(() => []),
      ]);
      setGroup(g);
      setPosts(p || []);
      setMembers(m || []);
      setEvents(e || []);
      setPendingInvites(pi || []);
      setJoinRequests(jr || []);
    } catch {
      setGroup(null);
    }
  };

  const respondRequest = async (reqId, action) => {
    try {
      await apiPost(`/api/group-requests/${reqId}/${action}`);
      load();
    } catch (err) { alert(err.data?.error || err.message); }
  };

  useEffect(() => { load(); }, [id]);

  // Group posts arrive via "group_post"; regular "post" events never belong here.
  const { subscribe } = useWebSocket();
  const noNewPosts = useCallback(() => false, []);
  useLivePosts(setPosts, noNewPosts);
  useEffect(() => {
    const unsub = subscribe("group_post", (payload) => {
      if (payload?.group_id !== id || !payload.post) return;
      setPosts((prev) => (prev.some((x) => x.id === payload.post.id) ? prev : [payload.post, ...prev]));
    });
    return unsub;
  }, [subscribe, id]);

  const createPost = async (e) => {
    e.preventDefault();
    setPostError("");
    const trimmed = postContent.trim();
    if (!trimmed && !postImage) { setPostError("Post must have content or an image"); return; }
    if (trimmed.length > 5000) { setPostError("Max 5000 characters"); return; }
    try {
      const form = new FormData();
      form.append("content", trimmed);
      if (postImage) form.append("image", postImage);
      await apiPost(`/api/groups/${id}/posts`, form);
      setPostContent(""); setPostImage(null); setPostError(""); load();
    } catch (err) { setPostError(err.data?.error || err.message); }
  };

  const createEvent = async (e) => {
    e.preventDefault();
    setEventError("");
    const title = eventForm.title.trim();
    const desc = eventForm.description.trim();
    if (!title) { setEventError("Event title is required"); return; }
    if (title.length > 100) { setEventError("Max 100 characters"); return; }
    if (desc.length > 1000) { setEventError("Max 1000 characters"); return; }
    if (!eventForm.event_time) { setEventError("Date/time is required"); return; }
    if (new Date(eventForm.event_time) <= new Date()) { setEventError("Must be in the future"); return; }
    try {
      await apiPost(`/api/groups/${id}/events`, { title, description: desc, event_time: eventForm.event_time });
      setEventForm({ title: "", description: "", event_time: "" }); setEventError(""); load();
    } catch (err) { setEventError(err.data?.error || err.message); }
  };

  const respondEvent = async (eventId, response) => {
    await apiPost(`/api/events/${eventId}`, { response });
    load();
  };

  const searchInvite = async (q) => {
    setInviteSearch(q);
    setInviteSuccess("");
    if (q.length < 1) { setInviteResults([]); return; }
    try {
      const data = await apiFetch(`/api/users/search?q=${encodeURIComponent(q)}`);
      const memberIds = new Set(members.map((m) => m.user_id));
      setInviteResults((data || []).filter((u) => !memberIds.has(u.id)));
    } catch { setInviteResults([]); }
  };

  const cancelInvite = async (invId) => {
    try {
      await apiDelete(`/api/group-invitations/${invId}`);
      load();
    } catch (err) { setInviteError(err.data?.error || err.message); }
  };

  const inviteUser = async (userId, name) => {
    setInviteError("");
    try {
      await apiPost(`/api/groups/${id}/invite`, { user_id: userId });
      setInviteSuccess(`Invitation sent to ${name}!`);
      setInviteSearch(""); setInviteResults([]);
      load();
    } catch (err) { setInviteError(err.data?.error || err.message); }
  };

  const isAdmin = group?.my_role === "admin";
  const isCreator = group?.creator?.id === user?.id;
  const groupImgRef = useRef(null);

  const changeGroupImage = async (e) => {
    const file = e.target.files[0];
    if (!file) return;
    try {
      const form = new FormData();
      form.append("image", file);
      await apiPut(`/api/groups/${id}/image`, form);
      load();
    } catch (err) { alert(err.data?.error || err.message); }
  };

  if (!group) return <p className="loading">Loading...</p>;

  if (!group.is_member) {
    return (
      <div>
        <div className="card" style={{ textAlign: "center" }}>
          <img src={groupImg(group.image_path)} alt="" style={{ width: "100%", maxHeight: 180, objectFit: "cover", borderRadius: "var(--radius-sm)", marginBottom: "1rem" }} />
          <h2>{group.title}</h2>
          <p style={{ color: "var(--text-secondary)" }}>{group.description}</p>
          <p className="meta" style={{ margin: "0.5rem 0 1rem" }}>Created by {group.creator?.first_name} {group.creator?.last_name}</p>
          {group.pending_invite_id ? (
            <div style={{ display: "flex", gap: "0.5rem", justifyContent: "center" }}>
              <button onClick={async () => {
                try { await apiPost(`/api/group-invitations/${group.pending_invite_id}/accept`); load(); }
                catch (err) { alert(err.data?.error || err.message); }
              }}>Accept Invitation</button>
              <button className="secondary" onClick={async () => {
                try { await apiPost(`/api/group-invitations/${group.pending_invite_id}/decline`); load(); }
                catch (err) { alert(err.data?.error || err.message); }
              }}>Decline</button>
            </div>
          ) : (
            <button onClick={async () => {
              try { await apiPost(`/api/groups/${id}/join`); load(); }
              catch (err) { alert(err.data?.error || err.message); }
            }}>Request to Join</button>
          )}
        </div>
      </div>
    );
  }

  return (
    <div>
      {/* Group Header */}
      <div className="card" style={{ padding: 0, overflow: "hidden" }}>
        <div style={{ position: "relative" }}>
          <img src={groupImg(group.image_path)} alt="" style={{ width: "100%", height: 160, objectFit: "cover" }} />
          {isAdmin && (
            <>
              <button className="secondary" onClick={() => groupImgRef.current?.click()}
                style={{ position: "absolute", bottom: 8, right: 8, padding: "0.3rem 0.6rem", fontSize: "0.78rem", opacity: 0.9 }}>
                📷 Change
              </button>
              <input ref={groupImgRef} type="file" accept="image/jpeg,image/png,image/gif" onChange={changeGroupImage} style={{ display: "none" }} />
            </>
          )}
        </div>
        <div style={{ padding: "1rem 1.25rem" }}>
          <h2 style={{ margin: 0 }}>{group.title}</h2>
          <p style={{ color: "var(--text-secondary)", margin: "0.3rem 0" }}>{group.description}</p>
          <div className="meta">
            {members.length} members · {isAdmin ? "Admin" : "Member"} · Created by {group.creator?.first_name} {group.creator?.last_name}
          </div>
          <button onClick={() => navigate(`/chat?group=${id}`)} style={{ marginTop: "0.75rem" }}>
            Group Chat
          </button>
        </div>
      </div>

      {/* Tabs */}
      <div style={{ display: "flex", gap: "0.25rem", marginBottom: "1rem" }}>
        {["posts", "events", "members", "invite", ...(isCreator ? ["requests"] : [])].map((t) => (
          <button
            key={t}
            className={tab === t ? "" : "secondary"}
            onClick={() => setTab(t)}
            style={{ textTransform: "capitalize", padding: "0.45rem 1rem", fontSize: "0.88rem" }}
          >
            {t === "posts" ? `Posts (${posts.length})`
              : t === "events" ? `Events (${events.length})`
              : t === "members" ? `Members (${members.length})`
              : t === "requests" ? `Requests (${joinRequests.length})`
              : "Invite"}
          </button>
        ))}
      </div>

      {/* Posts Tab */}
      {tab === "posts" && (
        <>
          <div className="card">
            <h3>Create Post</h3>
            <form onSubmit={createPost}>
              <textarea value={postContent} onChange={(e) => setPostContent(e.target.value)} rows={2} placeholder="Write something..." />
              <div className="row" style={{ marginTop: "0.3rem" }}>
                <FileUpload file={postImage} onChange={setPostImage} onRemove={() => setPostImage(null)} mini />
              </div>
              {postError && <p className="field-error">{postError}</p>}
              <button type="submit" style={{ marginTop: "0.5rem" }}>Post</button>
            </form>
          </div>
          <div className="feed">
            {posts.map((p) => <PostCard key={p.id} post={p} onRefresh={load} />)}
            {posts.length === 0 && <p className="meta" style={{ textAlign: "center", padding: "1rem" }}>No posts yet. Be the first to post!</p>}
          </div>
        </>
      )}

      {/* Events Tab */}
      {tab === "events" && (
        <>
          <div className="card">
            <h3>Create Event</h3>
            <form onSubmit={createEvent}>
              <input placeholder="Event title" value={eventForm.title} onChange={(e) => setEventForm({ ...eventForm, title: e.target.value })} />
              <textarea placeholder="Description (optional)" value={eventForm.description} onChange={(e) => setEventForm({ ...eventForm, description: e.target.value })} rows={2} style={{ marginTop: "0.5rem" }} />
              <label style={{ marginTop: "0.5rem" }}>Date & Time</label>
              <input type="datetime-local" value={eventForm.event_time} onChange={(e) => setEventForm({ ...eventForm, event_time: e.target.value })} min={new Date().toISOString().slice(0, 16)} />
              {eventError && <p className="field-error">{eventError}</p>}
              <button type="submit" style={{ marginTop: "0.5rem" }}>Create Event</button>
            </form>
          </div>
          <div className="feed">
            {events.map((ev) => {
              const isPast = new Date(ev.event_time) < new Date();
              return (
                <div key={ev.id} className="card" style={{ opacity: isPast ? 0.6 : 1 }}>
                  <div style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start" }}>
                    <div>
                      <h4 style={{ margin: 0 }}>{ev.title}</h4>
                      {ev.description && <p style={{ margin: "0.3rem 0", color: "var(--text-secondary)" }}>{ev.description}</p>}
                    </div>
                    {isPast && <span className="meta" style={{ background: "var(--card-hover)", padding: "0.2rem 0.5rem", borderRadius: 6, fontSize: "0.75rem" }}>Past</span>}
                  </div>
                  <p className="meta" style={{ margin: "0.3rem 0" }}>
                    {new Date(ev.event_time).toLocaleString()} · by {ev.creator?.first_name} {ev.creator?.last_name}
                  </p>
                  <div className="action-bar" style={{ margin: "0.5rem 0" }}>
                    <button
                      className={`action-btn ${ev.my_response === "going" ? "action-like" : ""}`}
                      onClick={() => respondEvent(ev.id, "going")}
                    >
                      ✓ Going ({ev.going_count || 0})
                    </button>
                    <button
                      className={`action-btn ${ev.my_response === "not_going" ? "action-dislike" : ""}`}
                      onClick={() => respondEvent(ev.id, "not_going")}
                    >
                      ✕ Not Going ({ev.not_going_count || 0})
                    </button>
                  </div>
                </div>
              );
            })}
            {events.length === 0 && <p className="meta" style={{ textAlign: "center", padding: "1rem" }}>No events yet.</p>}
          </div>
        </>
      )}

      {/* Members Tab */}
      {tab === "members" && (
        <div className="card">
          {members.map((m) => (
            <div key={m.user_id} className="follower-item" onClick={() => navigate(`/profile/${m.user_id}`)}>
              <Avatar path={m.user?.avatar_path} size={36} />
              <div style={{ flex: 1 }}>
                <div style={{ fontWeight: 600, fontSize: "0.9rem" }}>{m.user?.first_name} {m.user?.last_name}</div>
                {m.user?.nickname && <div className="meta">@{m.user.nickname}</div>}
              </div>
              <span className="meta" style={{
                padding: "0.2rem 0.5rem",
                borderRadius: 6,
                background: m.role === "admin" ? "var(--primary-light)" : "var(--card-hover)",
                color: m.role === "admin" ? "var(--primary)" : "var(--muted)",
                fontSize: "0.75rem",
                fontWeight: 600,
              }}>
                {m.role}
              </span>
            </div>
          ))}
        </div>
      )}

      {/* Join Requests Tab (creator only) */}
      {tab === "requests" && isCreator && (
        <div className="card">
          <h3>Join Requests</h3>
          {joinRequests.length === 0 && (
            <p className="meta" style={{ textAlign: "center", padding: "1rem" }}>No pending join requests</p>
          )}
          {joinRequests.map((req) => (
            <div key={req.id} className="follower-item" style={{ justifyContent: "space-between" }}>
              <div style={{ display: "flex", alignItems: "center", gap: "0.5rem", cursor: "pointer" }} onClick={() => navigate(`/profile/${req.user?.id}`)}>
                <Avatar path={req.user?.avatar_path} size={32} />
                <div>
                  <div style={{ fontWeight: 600, fontSize: "0.9rem" }}>{req.user?.first_name} {req.user?.last_name}</div>
                  {req.user?.nickname && <div className="meta">@{req.user.nickname}</div>}
                </div>
              </div>
              <div style={{ display: "flex", gap: "0.4rem" }}>
                <button style={{ padding: "0.3rem 0.7rem", fontSize: "0.82rem" }} onClick={() => respondRequest(req.id, "accept")}>
                  Accept
                </button>
                <button className="danger" style={{ padding: "0.3rem 0.7rem", fontSize: "0.82rem" }} onClick={() => respondRequest(req.id, "decline")}>
                  Reject
                </button>
              </div>
            </div>
          ))}
        </div>
      )}

      {/* Invite Tab */}
      {tab === "invite" && (
        <div className="card">
          <h3>Invite Members</h3>
          <input
            placeholder="Search by name, nickname, or email..."
            value={inviteSearch}
            onChange={(e) => searchInvite(e.target.value)}
          />
          {inviteError && <p className="field-error">{inviteError}</p>}
          {inviteSuccess && <p style={{ color: "var(--success)", fontSize: "0.85rem", marginTop: "0.3rem" }}>{inviteSuccess}</p>}

          {inviteResults.length > 0 && (
            <div style={{ marginTop: "0.5rem" }}>
              {inviteResults.map((u) => (
                <div key={u.id} className="follower-item" style={{ justifyContent: "space-between" }}>
                  <div style={{ display: "flex", alignItems: "center", gap: "0.5rem" }}>
                    <Avatar path={u.avatar_path} size={32} />
                    <div>
                      <div style={{ fontWeight: 600, fontSize: "0.9rem" }}>{u.first_name} {u.last_name}</div>
                      {u.nickname && <div className="meta">@{u.nickname}</div>}
                    </div>
                  </div>
                  <button style={{ padding: "0.3rem 0.7rem", fontSize: "0.82rem" }} onClick={() => inviteUser(u.id, u.first_name)}>
                    Invite
                  </button>
                </div>
              ))}
            </div>
          )}

          {inviteSearch && inviteResults.length === 0 && (
            <p className="meta" style={{ textAlign: "center", padding: "1rem" }}>No users found</p>
          )}

          {!inviteSearch && pendingInvites.length === 0 && (
            <p className="meta" style={{ textAlign: "center", padding: "1rem" }}>Search for users to invite them to this group</p>
          )}

          {pendingInvites.length > 0 && (
            <div style={{ marginTop: "1rem" }}>
              <h4 style={{ marginBottom: "0.5rem" }}>Pending Invitations ({pendingInvites.length})</h4>
              {pendingInvites.map((inv) => (
                <div key={inv.id} className="follower-item" style={{ justifyContent: "space-between" }}>
                  <div style={{ display: "flex", alignItems: "center", gap: "0.5rem" }}>
                    <Avatar path={inv.user?.avatar_path} size={32} />
                    <div>
                      <div style={{ fontWeight: 600, fontSize: "0.9rem" }}>{inv.user?.first_name} {inv.user?.last_name}</div>
                      {inv.user?.nickname && <div className="meta">@{inv.user.nickname}</div>}
                    </div>
                  </div>
                  <button className="danger" style={{ padding: "0.3rem 0.7rem", fontSize: "0.82rem" }} onClick={() => cancelInvite(inv.id)}>
                    Cancel
                  </button>
                </div>
              ))}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
