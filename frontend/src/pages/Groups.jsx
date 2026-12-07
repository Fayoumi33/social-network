import { useEffect, useState, useRef } from "react";
import { Link } from "react-router-dom";
import { apiFetch, apiPost, apiDelete } from "../api/client";

const API_BASE = import.meta.env.VITE_API_URL || "http://localhost:8080";

const DEFAULT_GROUP = `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 80"><rect fill="#e2e8f0" width="120" height="80" rx="8"/><circle cx="40" cy="32" r="10" fill="#94a3b8"/><circle cx="60" cy="28" r="12" fill="#94a3b8"/><circle cx="80" cy="32" r="10" fill="#94a3b8"/><rect x="20" y="50" width="80" height="20" rx="10" fill="#94a3b8"/></svg>`)}`;

function groupImg(path) {
  return path ? `${API_BASE}/uploads/${path}` : DEFAULT_GROUP;
}

export default function Groups() {
  const [groups, setGroups] = useState([]);
  const [requestStatus, setRequestStatus] = useState({});
  const [title, setTitle] = useState("");
  const [description, setDescription] = useState("");
  const [image, setImage] = useState(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const fileRef = useRef(null);

  const load = async () => {
    setLoading(true);
    try {
      const data = await apiFetch("/api/groups");
      setGroups(data || []);
      const statuses = {};
      for (const g of (data || [])) {
        if (!g.is_member) {
          try {
            const s = await apiFetch(`/api/groups/${g.id}/request-status`);
            statuses[g.id] = s.status;
          } catch { statuses[g.id] = "none"; }
        }
      }
      setRequestStatus(statuses);
    } catch { setGroups([]); }
    setLoading(false);
  };

  useEffect(() => { load(); }, []);

  const create = async (e) => {
    e.preventDefault();
    setError("");
    const t = title.trim();
    const d = description.trim();
    if (!t) { setError("Group title is required"); return; }
    if (t.length < 3) { setError("Title must be at least 3 characters"); return; }
    if (t.length > 100) { setError("Title must be 100 characters or less"); return; }
    if (d.length > 500) { setError("Description must be 500 characters or less"); return; }
    try {
      const form = new FormData();
      form.append("title", t);
      form.append("description", d);
      if (image) form.append("image", image);
      await apiPost("/api/groups", form);
      setTitle(""); setDescription(""); setImage(null); setError("");
      if (fileRef.current) fileRef.current.value = "";
      load();
    } catch (err) { setError(err.data?.error || err.message); }
  };

  const acceptInvite = async (invId) => {
    try { await apiPost(`/api/group-invitations/${invId}/accept`); load(); }
    catch (err) { alert(err.data?.error || err.message); }
  };
  const declineInvite = async (invId) => {
    try { await apiPost(`/api/group-invitations/${invId}/decline`); load(); }
    catch (err) { alert(err.data?.error || err.message); }
  };

  const requestJoin = async (id) => {
    try { await apiPost(`/api/groups/${id}/join`); setRequestStatus((p) => ({ ...p, [id]: "pending" })); }
    catch (err) { alert(err.data?.error || err.message); }
  };
  const cancelRequest = async (id) => {
    try { await apiDelete(`/api/groups/${id}/join`); setRequestStatus((p) => ({ ...p, [id]: "none" })); }
    catch (err) { alert(err.data?.error || err.message); }
  };

  return (
    <div>
      <div className="card">
        <h3>Create Group</h3>
        <form onSubmit={create}>
          <input placeholder="Group title (3-100 chars)" value={title} onChange={(e) => setTitle(e.target.value)} />
          <textarea placeholder="Description (optional, max 500)" value={description} onChange={(e) => setDescription(e.target.value)} rows={2} style={{ marginTop: "0.5rem" }} />
          <label style={{ marginTop: "0.5rem" }}>Group Image <span style={{ color: "var(--muted)", fontWeight: 400 }}>(optional)</span></label>
          <div className="file-upload-mini" onClick={() => fileRef.current?.click()} style={{ marginTop: "0.25rem" }}>
            {image ? (
              <span>{image.name} <button type="button" className="secondary" style={{ padding: "0 0.3rem", fontSize: "0.72rem", marginLeft: "0.3rem" }} onClick={(e) => { e.stopPropagation(); setImage(null); if (fileRef.current) fileRef.current.value = ""; }}>✕</button></span>
            ) : (
              <span>📷 Choose image</span>
            )}
            <input ref={fileRef} type="file" accept="image/jpeg,image/png,image/gif" onChange={(e) => setImage(e.target.files[0])} style={{ display: "none" }} />
          </div>
          {error && <p className="field-error">{error}</p>}
          <button type="submit" style={{ marginTop: "0.75rem" }}>Create Group</button>
        </form>
      </div>

      <h2>Browse Groups</h2>
      {loading ? <p className="loading">Loading...</p> : (
        <div className="feed">
          {groups.map((g) => (
            <div key={g.id} className="card" style={{ display: "flex", gap: "1rem", alignItems: "center" }}>
              <img
                src={groupImg(g.image_path)}
                alt=""
                style={{ width: 64, height: 64, borderRadius: "var(--radius-sm)", objectFit: "cover", flexShrink: 0 }}
              />
              <div style={{ flex: 1, minWidth: 0 }}>
                <Link to={`/groups/${g.id}`} style={{ fontWeight: 700, fontSize: "1.05rem" }}>{g.title}</Link>
                {g.description && <p style={{ color: "var(--text-secondary)", fontSize: "0.88rem", margin: "0.15rem 0" }}>{g.description}</p>}
                <p className="meta">{g.member_count || 0} members · by {g.creator?.first_name} {g.creator?.last_name}</p>
              </div>
              <div style={{ flexShrink: 0, display: "flex", gap: "0.3rem" }}>
                {g.is_member ? (
                  <span style={{ padding: "0.3rem 0.7rem", borderRadius: "var(--radius-full)", background: "var(--success-light)", color: "var(--success)", fontWeight: 600, fontSize: "0.82rem" }}>Member</span>
                ) : g.pending_invite_id ? (
                  <>
                    <button onClick={() => acceptInvite(g.pending_invite_id)} style={{ fontSize: "0.85rem" }}>Accept</button>
                    <button className="secondary" onClick={() => declineInvite(g.pending_invite_id)} style={{ fontSize: "0.85rem" }}>Decline</button>
                  </>
                ) : requestStatus[g.id] === "pending" ? (
                  <button className="secondary" onClick={() => cancelRequest(g.id)} style={{ fontSize: "0.85rem" }}>Cancel Request</button>
                ) : (
                  <button onClick={() => requestJoin(g.id)} style={{ fontSize: "0.85rem" }}>Request to Join</button>
                )}
              </div>
            </div>
          ))}
          {groups.length === 0 && <p className="meta" style={{ textAlign: "center", padding: "2rem" }}>No groups yet. Create the first one!</p>}
        </div>
      )}
    </div>
  );
}
