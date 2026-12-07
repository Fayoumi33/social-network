import { useEffect, useState } from "react";
import { apiFetch, apiPost, apiPut, apiDelete } from "../api/client";
import { useAuth } from "../context/AuthContext";
import { useWebSocket } from "../context/WebSocketContext";
import { Link } from "react-router-dom";
import Avatar from "./Avatar";
import FileUpload from "./FileUpload";

const API = import.meta.env.VITE_API_URL || "http://localhost:8080";

const Icon = ({ d, size = 16, stroke = "currentColor", fill = "none" }) => (
  <svg width={size} height={size} viewBox="0 0 24 24" fill={fill} stroke={stroke} strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">{typeof d === "string" ? <path d={d} /> : d}</svg>
);

const ThumbUp = ({ active }) => <Icon d="M14 9V5a3 3 0 0 0-3-3l-4 9v11h11.28a2 2 0 0 0 2-1.7l1.38-9a2 2 0 0 0-2-2.3H14z M4 22H2a1 1 0 0 1-1-1v-9a1 1 0 0 1 1-1h2" stroke={active ? "var(--primary)" : "currentColor"} />;
const ThumbDown = ({ active }) => <Icon d="M10 15v4a3 3 0 0 0 3 3l4-9V2H5.72a2 2 0 0 0-2 1.7l-1.38 9a2 2 0 0 0 2 2.3H10z M20 2h2a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1h-2" stroke={active ? "var(--danger)" : "currentColor"} />;

export default function PostCard({ post, onRefresh }) {
  const { user } = useAuth();
  const { subscribe } = useWebSocket();
  const [comment, setComment] = useState("");
  const [commentImage, setCommentImage] = useState(null);
  const [comments, setComments] = useState([]);
  const [showComments, setShowComments] = useState(false);
  const [editing, setEditing] = useState(false);
  const [editContent, setEditContent] = useState(post.content);
  const [editingCommentId, setEditingCommentId] = useState(null);
  const [editCommentContent, setEditCommentContent] = useState("");
  const [replyTo, setReplyTo] = useState(null);
  const [replyContent, setReplyContent] = useState("");
  const [error, setError] = useState("");
  const [commentCount, setCommentCount] = useState(post.comment_count || 0);
  const [likes, setLikes] = useState(post.like_count || 0);
  const [dislikes, setDislikes] = useState(post.dislike_count || 0);
  const [myReaction, setMyReaction] = useState(post.my_reaction || "");

  const isOwner = user?.id === post.user_id;

  // Pages patch post props from live "post_reaction" events — mirror them here.
  useEffect(() => {
    setLikes(post.like_count || 0);
    setDislikes(post.dislike_count || 0);
  }, [post.like_count, post.dislike_count]);

  const loadComments = async () => {
    const data = await apiFetch(`/api/posts/${post.id}/comments`) || [];
    setComments(data);
    let total = data.length;
    data.forEach((c) => { if (c.replies) total += c.replies.length; });
    setCommentCount(total);
  };

  // Live comment activity from other users on this post.
  useEffect(() => {
    const forThisPost = (handler) => (payload) => {
      if (payload?.post_id !== post.id) return;
      handler(payload);
    };
    const unsubs = [
      subscribe("comment", forThisPost(() => {
        if (showComments) loadComments();
        else setCommentCount((c) => c + 1);
      })),
      subscribe("comment_deleted", forThisPost(() => {
        if (showComments) loadComments();
        else setCommentCount((c) => Math.max(0, c - 1));
      })),
      subscribe("comment_updated", forThisPost(() => { if (showComments) loadComments(); })),
      subscribe("comment_reaction", forThisPost(() => { if (showComments) loadComments(); })),
    ];
    return () => unsubs.forEach((u) => u());
  }, [subscribe, post.id, showComments]);

  const reactPost = async (type) => {
    const res = await apiPost(`/api/posts/${post.id}/react`, { type });
    setLikes(res.like_count || 0);
    setDislikes(res.dislike_count || 0);
    setMyReaction(res.my_reaction || "");
  };

  const reactComment = async (id, type) => { await apiPost(`/api/comments/${id}/react`, { type }); loadComments(); };

  const submitComment = async (e) => {
    e.preventDefault(); setError("");
    const t = comment.trim();
    if (!t && !commentImage) { setError("Comment must have text or an image"); return; }
    if (t.length > 2000) { setError("Max 2000 characters"); return; }
    try {
      const f = new FormData(); f.append("content", t);
      if (commentImage) f.append("image", commentImage);
      await apiPost(`/api/posts/${post.id}/comments`, f);
      setComment(""); setCommentImage(null); setError(""); loadComments();
    } catch (err) { setError(err.data?.error || err.message); }
  };

  const submitReply = async (parentId) => {
    setError("");
    const t = replyContent.trim();
    if (!t) { setError("Reply cannot be empty"); return; }
    try {
      const f = new FormData(); f.append("content", t); f.append("parent_id", parentId);
      await apiPost(`/api/posts/${post.id}/comments`, f);
      setReplyTo(null); setReplyContent(""); setError(""); loadComments();
    } catch (err) { setError(err.data?.error || err.message); }
  };

  const deletePost = async () => { if (!confirm("Delete this post?")) return; await apiDelete(`/api/posts/${post.id}`); if (onRefresh) onRefresh(); };
  const saveEdit = async () => {
    setError(""); const t = editContent.trim();
    if (!t) { setError("Cannot be empty"); return; }
    try { await apiPut(`/api/posts/${post.id}`, { content: t }); setEditing(false); setError(""); if (onRefresh) onRefresh(); }
    catch (err) { setError(err.data?.error || err.message); }
  };
  const deleteComment = async (id) => { if (!confirm("Delete?")) return; await apiDelete(`/api/comments/${id}`); loadComments(); };
  const saveEditComment = async (id) => {
    setError(""); const t = editCommentContent.trim();
    if (!t) { setError("Cannot be empty"); return; }
    try { await apiPut(`/api/comments/${id}`, { content: t }); setEditingCommentId(null); setError(""); loadComments(); }
    catch (err) { setError(err.data?.error || err.message); }
  };

  const toggleComments = () => { if (!showComments) loadComments(); setShowComments((v) => !v); };
  const author = post.author || { first_name: "Unknown", last_name: "", id: post.user_id };
  const privacyLabel = { public: "Public", almost_private: "Followers", private: "Private" }[post.privacy] || post.privacy;

  const actionBtn = (onClick, icon, label, active, variant) => (
    <button className={`action-btn ${active ? `action-${variant}` : ""}`} onClick={onClick}>
      {icon} <span>{label}</span>
    </button>
  );

  const renderComment = (c, isReply = false) => (
    <div key={c.id} className={`comment ${isReply ? "comment-reply" : ""}`}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: "0.2rem" }}>
        <div style={{ display: "flex", alignItems: "center", gap: "0.4rem" }}>
          <Avatar path={c.author?.avatar_path} size={22} />
          <Link to={`/profile/${c.user_id}`} style={{ fontWeight: 600, fontSize: "0.84rem", color: "var(--text)" }}>{c.author?.first_name} {c.author?.last_name}</Link>
          <span className="meta">{new Date(c.created_at).toLocaleString()}</span>
        </div>
        {user?.id === c.user_id && editingCommentId !== c.id && (
          <div style={{ display: "flex", gap: "0.15rem" }}>
            <button className="icon-btn" title="Edit" onClick={() => { setEditingCommentId(c.id); setEditCommentContent(c.content); }}>
              <Icon d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7 M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z" size={13} />
            </button>
            <button className="icon-btn icon-btn-danger" title="Delete" onClick={() => deleteComment(c.id)}>
              <Icon d="M3 6h18 M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" size={13} />
            </button>
          </div>
        )}
      </div>
      {editingCommentId === c.id ? (
        <div>
          <textarea value={editCommentContent} maxLength={2000} onChange={(e) => setEditCommentContent(e.target.value)} rows={2} style={{ fontSize: "0.85rem" }} />
          {error && <p className="field-error">{error}</p>}
          <div className="row" style={{ gap: "0.3rem", marginTop: "0.25rem" }}>
            <button style={{ padding: "0.25rem 0.6rem", fontSize: "0.78rem" }} onClick={() => saveEditComment(c.id)}>Save</button>
            <button className="secondary" style={{ padding: "0.25rem 0.6rem", fontSize: "0.78rem" }} onClick={() => { setEditingCommentId(null); setError(""); }}>Cancel</button>
          </div>
        </div>
      ) : (
        <>
          <p style={{ margin: "0.1rem 0 0.3rem", fontSize: "0.9rem" }}>{c.content}</p>
          {c.image_path && <img src={`${API}/uploads/${c.image_path}`} alt="" style={{ maxWidth: "100%", borderRadius: 6, marginBottom: 4 }} />}
          <div className="action-bar">
            {actionBtn(() => reactComment(c.id, "like"), <ThumbUp active={c.my_reaction === "like"} />, c.like_count || 0, c.my_reaction === "like", "like")}
            {actionBtn(() => reactComment(c.id, "dislike"), <ThumbDown active={c.my_reaction === "dislike"} />, c.dislike_count || 0, c.my_reaction === "dislike", "dislike")}
            {!isReply && (
              <button className="action-btn" onClick={() => setReplyTo(replyTo === c.id ? null : c.id)}>
                <Icon d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" size={14} /> <span>Reply</span>
              </button>
            )}
          </div>
          {replyTo === c.id && (
            <div style={{ marginTop: "0.4rem", display: "flex", gap: "0.3rem" }}>
              <input value={replyContent} maxLength={2000} onChange={(e) => setReplyContent(e.target.value)} placeholder={`Reply to ${c.author?.first_name}...`} style={{ fontSize: "0.85rem" }} />
              <button style={{ padding: "0.3rem 0.7rem", fontSize: "0.8rem", flexShrink: 0 }} onClick={() => submitReply(c.id)}>Send</button>
            </div>
          )}
        </>
      )}
      {c.replies?.map((r) => renderComment(r, true))}
    </div>
  );

  return (
    <div className="card post-card">
      <div className="author" style={{ display: "flex", justifyContent: "space-between", alignItems: "flex-start" }}>
        <div style={{ display: "flex", alignItems: "center", gap: "0.6rem" }}>
          <Avatar path={author.avatar_path} size={40} />
          <div>
            <Link to={`/profile/${author.id}`} style={{ fontWeight: 600, color: "var(--text)" }}>{author.first_name} {author.last_name}</Link>
            <div className="meta">{new Date(post.created_at).toLocaleString()} · {privacyLabel}</div>
          </div>
        </div>
        {isOwner && (
          <div style={{ display: "flex", gap: "0.2rem" }}>
            <button className="icon-btn" title="Edit" onClick={() => { setEditing(!editing); setEditContent(post.content); }}>
              <Icon d="M11 4H4a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h14a2 2 0 0 0 2-2v-7 M18.5 2.5a2.121 2.121 0 0 1 3 3L12 15l-4 1 1-4 9.5-9.5z" size={15} />
            </button>
            <button className="icon-btn icon-btn-danger" title="Delete" onClick={deletePost}>
              <Icon d="M3 6h18 M19 6v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V6m3 0V4a2 2 0 0 1 2-2h4a2 2 0 0 1 2 2v2" size={15} />
            </button>
          </div>
        )}
      </div>

      {editing ? (
        <div style={{ marginTop: "0.5rem" }}>
          <textarea value={editContent} onChange={(e) => setEditContent(e.target.value)} rows={3} />
          {error && <p className="field-error">{error}</p>}
          <div className="row" style={{ marginTop: "0.3rem" }}>
            <button onClick={saveEdit}>Save</button>
            <button className="secondary" onClick={() => { setEditing(false); setError(""); }}>Cancel</button>
          </div>
        </div>
      ) : (
        <p style={{ margin: "0.6rem 0" }}>{post.content}</p>
      )}
      {post.image_path && <img src={`${API}/uploads/${post.image_path}`} alt="" />}

      <div className="action-bar" style={{ marginTop: "0.5rem" }}>
        {actionBtn(() => reactPost("like"), <ThumbUp active={myReaction === "like"} />, likes, myReaction === "like", "like")}
        {actionBtn(() => reactPost("dislike"), <ThumbDown active={myReaction === "dislike"} />, dislikes, myReaction === "dislike", "dislike")}
        <button className="action-btn" onClick={toggleComments}>
          <Icon d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" size={16} />
          <span>{showComments ? "Hide" : `Comments (${commentCount})`}</span>
        </button>
      </div>

      {showComments && (
        <div className="comments">
          <div className="comments-list">
            {comments.length === 0 && <p className="meta" style={{ padding: "0.5rem 0" }}>No comments yet</p>}
            {comments.map((c) => renderComment(c))}
          </div>
          {error && editingCommentId === null && replyTo === null && <p className="field-error">{error}</p>}
          <form onSubmit={submitComment} style={{ marginTop: "0.5rem" }}>
            <input placeholder="Write a comment..." maxLength={2000} value={comment} onChange={(e) => setComment(e.target.value)} />
            <div className="row" style={{ marginTop: "0.3rem" }}>
              <FileUpload file={commentImage} onChange={setCommentImage} onRemove={() => setCommentImage(null)} mini />
              <button type="submit" style={{ fontSize: "0.85rem" }}>Comment</button>
            </div>
          </form>
        </div>
      )}
    </div>
  );
}
