import { useEffect, useState } from "react";
import { apiFetch, apiPost } from "../api/client";
import { useAuth } from "../context/AuthContext";
import PostCard from "../components/PostCard";
import FileUpload from "../components/FileUpload";
import useLivePosts from "../hooks/useLivePosts";

export default function Posts() {
  const { user } = useAuth();
  const [content, setContent] = useState("");
  const [privacy, setPrivacy] = useState("public");
  const [image, setImage] = useState(null);
  const [posts, setPosts] = useState([]);
  const [loading, setLoading] = useState(true);
  const [followers, setFollowers] = useState([]);
  const [selectedFollowers, setSelectedFollowers] = useState([]);
  const [error, setError] = useState("");

  const load = async () => {
    setLoading(true);
    try {
      const data = await apiFetch("/api/posts");
      setPosts(data || []);
    } catch {
      setPosts([]);
    }
    setLoading(false);
  };

  const loadFollowers = async () => {
    if (!user) return;
    try {
      const data = await apiFetch(`/api/users/${user.id}/followers`);
      setFollowers(data || []);
    } catch {
      setFollowers([]);
    }
  };

  useEffect(() => {
    load();
    loadFollowers();
  }, []);

  useLivePosts(setPosts);

  const toggleFollower = (id) => {
    setSelectedFollowers((prev) =>
      prev.includes(id) ? prev.filter((f) => f !== id) : [...prev, id]
    );
  };

  const submit = async (e) => {
    e.preventDefault();
    setError("");

    const trimmed = content.trim();
    if (!trimmed && !image) {
      setError("Post must have content or an image");
      return;
    }
    if (trimmed.length > 5000) {
      setError("Post content must be 5000 characters or less");
      return;
    }
    if (privacy === "private" && selectedFollowers.length === 0) {
      setError("Select at least one follower for a private post");
      return;
    }

    try {
      const form = new FormData();
      form.append("content", trimmed);
      form.append("privacy", privacy);
      if (image) form.append("image", image);
      if (privacy === "private") {
        selectedFollowers.forEach((id) => form.append("allowed_users", id));
      }
      await apiPost("/api/posts", form);
      setContent("");
      setPrivacy("public");
      setImage(null);
      setSelectedFollowers([]);
      setError("");
      load();
    } catch (err) {
      setError(err.data?.error || err.message);
    }
  };

  return (
    <div>
      <div className="card">
        <h3>Create Post</h3>
        <form onSubmit={submit}>
          <textarea
            placeholder="What's on your mind?"
            value={content}
            onChange={(e) => setContent(e.target.value)}
            rows={3}
          />
          <p style={{ textAlign: "right", fontSize: "0.8rem", color: content.length > 5000 ? "var(--danger)" : "var(--muted)", margin: "0.2rem 0" }}>{content.length}/5000</p>
          <div className="row" style={{ marginTop: "0.5rem" }}>
            <select value={privacy} onChange={(e) => setPrivacy(e.target.value)}>
              <option value="public">Public</option>
              <option value="almost_private">Almost Private (followers)</option>
              <option value="private">Private (selected followers)</option>
            </select>
            <FileUpload file={image} onChange={setImage} onRemove={() => setImage(null)} mini />
          </div>
          {privacy === "private" && (
            <div style={{ marginTop: "0.5rem" }}>
              <p style={{ fontWeight: 600, marginBottom: "0.25rem" }}>Select who can see this post:</p>
              {followers.length === 0 ? (
                <p className="meta">You have no followers yet.</p>
              ) : (
                <div style={{ maxHeight: 150, overflowY: "auto", border: "1px solid var(--border)", borderRadius: 6, padding: "0.5rem" }}>
                  {followers.map((f) => (
                    <label key={f.id} style={{ display: "flex", alignItems: "center", gap: "0.5rem", cursor: "pointer", padding: "0.25rem 0" }}>
                      <input
                        type="checkbox"
                        checked={selectedFollowers.includes(f.id)}
                        onChange={() => toggleFollower(f.id)}
                        style={{ width: "auto" }}
                      />
                      {f.first_name} {f.last_name}
                    </label>
                  ))}
                </div>
              )}
            </div>
          )}
          {error && <p className="field-error">{error}</p>}
          <button type="submit" style={{ marginTop: "0.5rem" }}>Post</button>
        </form>
      </div>

      <h2>Posts</h2>
      {loading ? (
        <p>Loading...</p>
      ) : (
        <div className="feed">
          {posts.map((p) => (
            <PostCard key={p.id} post={p} onRefresh={load} />
          ))}
          {posts.length === 0 && <p>No posts yet.</p>}
        </div>
      )}
    </div>
  );
}
