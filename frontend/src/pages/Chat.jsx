import { useEffect, useRef, useState, useCallback } from "react";
import { useParams, useSearchParams, useNavigate } from "react-router-dom";
import { useAuth } from "../context/AuthContext";
import { useWebSocket } from "../context/WebSocketContext";
import { apiFetch, apiPut, apiDelete } from "../api/client";
import Avatar from "../components/Avatar";
import ConfirmDialog from "../components/ConfirmDialog";

const EMOJI_LIST = [
  "😀", "😂", "😍", "🥰", "😎", "🤔", "😢", "😡", "🥳", "😱",
  "👍", "👎", "❤️", "🔥", "🎉", "👏", "🙏", "💪", "✨", "💯",
  "😊", "😄", "😁", "🤣", "😘", "🤗", "😏", "😴", "🤮", "🤝",
  "👀", "🙌", "💀", "🫡", "🤡", "😤", "🥺", "😈", "💩", "🤯",
];

export default function Chat() {
  const { user } = useAuth();
  const { userId } = useParams();
  const [searchParams] = useSearchParams();
  const navigate = useNavigate();
  const groupId = searchParams.get("group");
  const { subscribe, send: wsSend, setViewing } = useWebSocket();
  const [conversations, setConversations] = useState([]);
  const [messages, setMessages] = useState([]);
  const [input, setInput] = useState("");
  const [showEmoji, setShowEmoji] = useState(false);
  const [searchQuery, setSearchQuery] = useState("");
  const [searchResults, setSearchResults] = useState([]);
  const [chatError, setChatError] = useState("");
  const [peerUser, setPeerUser] = useState(null);
  const [editingId, setEditingId] = useState(null);
  const [editingText, setEditingText] = useState("");
  const [confirmDeleteId, setConfirmDeleteId] = useState(null);
  const bottomRef = useRef(null);
  const inputRef = useRef(null);

  // Grow the textarea with its content, up to a max height, then scroll inside it.
  useEffect(() => {
    const el = inputRef.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${Math.min(el.scrollHeight, 120)}px`;
  }, [input]);

  const activeId = groupId || userId;
  const isGroup = !!groupId;

  const loadConversations = useCallback(async () => {
    try {
      const data = await apiFetch("/api/chats");
      setConversations(data || []);
    } catch {
      setConversations([]);
    }
  }, []);

  const loadMessages = useCallback(async () => {
    if (!activeId) return;
    const path = isGroup ? `/api/chats/group/${activeId}` : `/api/chats/${activeId}`;
    try {
      const data = await apiFetch(path);
      setMessages(data || []);
    } catch {
      setMessages([]);
    }
  }, [activeId, isGroup]);

  useEffect(() => { loadConversations(); }, [loadConversations]);

  // Keep the sidebar fresh whenever any message arrives, changes, or is
  // removed, even for other conversations (the preview text may change).
  useEffect(() => {
    const unsubs = ["message", "message_edited", "message_deleted"].map((t) =>
      subscribe(t, () => loadConversations())
    );
    return () => unsubs.forEach((u) => u());
  }, [subscribe, loadConversations]);

  useEffect(() => {
    if (!userId) { setPeerUser(null); return; }
    let cancelled = false;
    apiFetch(`/api/users/${userId}`)
      .then((u) => { if (!cancelled) setPeerUser(u); })
      .catch(() => { if (!cancelled) setPeerUser(null); });
    return () => { cancelled = true; };
  }, [userId]);

  useEffect(() => {
    loadMessages();
    setChatError("");
    if (!activeId) return;

    // Tell the server this conversation is on screen so it skips
    // message notifications for it while we watch it live.
    setViewing(isGroup ? { group_id: groupId } : { receiver_id: userId });

    const unsubMessage = subscribe("message", (msg) => {
      const inThisChat = isGroup
        ? msg.group_id === groupId
        : msg.sender_id === userId || msg.receiver_id === userId;
      if (!inThisChat) return;
      setMessages((prev) => {
        if (prev.some((m) => m.id === msg.id)) return prev;
        return [...prev.filter((m) => m.id), msg];
      });
    });
    const unsubEdited = subscribe("message_edited", (msg) => {
      setMessages((prev) => prev.map((m) =>
        m.id === msg.id ? { ...m, content: msg.content, edited_at: msg.edited_at } : m
      ));
    });
    const unsubDeleted = subscribe("message_deleted", (payload) => {
      setMessages((prev) => prev.filter((m) => m.id !== payload.id));
    });
    const unsubError = subscribe("error", (payload) => {
      setChatError(payload?.content || "Message could not be sent");
      setMessages((prev) => prev.filter((m) => m.id));
    });
    return () => {
      setViewing(null);
      unsubMessage();
      unsubEdited();
      unsubDeleted();
      unsubError();
    };
  }, [activeId, isGroup, groupId, userId, loadMessages, subscribe, setViewing]);

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: "smooth" });
  }, [messages]);

  const send = (e) => {
    e.preventDefault();
    const trimmed = input.trim();
    if (!trimmed) return;
    if (trimmed.length > 5000) {
      setChatError("Message must be 5000 characters or less");
      return;
    }
    setChatError("");
    const msg = isGroup ? { group_id: groupId, content: trimmed } : { receiver_id: userId, content: trimmed };
    if (!wsSend(msg)) {
      setChatError("Connection lost — reconnecting, please try again");
      return;
    }
    setMessages((prev) => [...prev, { sender_id: user.id, content: trimmed, created_at: new Date().toISOString() }]);
    setInput("");
    setShowEmoji(false);
  };

  const startEdit = (m) => {
    setEditingId(m.id);
    setEditingText(m.content);
  };

  const saveEdit = async () => {
    const trimmed = editingText.trim();
    if (!trimmed || trimmed.length > 5000) return;
    try {
      const updated = await apiPut(`/api/messages/${editingId}`, { content: trimmed });
      setMessages((prev) => prev.map((m) =>
        m.id === updated.id ? { ...m, content: updated.content, edited_at: updated.edited_at } : m
      ));
      setEditingId(null);
    } catch (err) {
      setChatError(err.message || "Failed to edit message");
    }
  };

  const removeMessage = async () => {
    const id = confirmDeleteId;
    setConfirmDeleteId(null);
    if (!id) return;
    try {
      await apiDelete(`/api/messages/${id}`);
      setMessages((prev) => prev.filter((m) => m.id !== id));
    } catch (err) {
      setChatError(err.message || "Failed to delete message");
    }
  };

  const searchUsers = async (q) => {
    setSearchQuery(q);
    if (q.length < 1) { setSearchResults([]); return; }
    try {
      const data = await apiFetch(`/api/users/search?q=${encodeURIComponent(q)}`);
      setSearchResults(data || []);
    } catch {
      setSearchResults([]);
    }
  };

  const openConversation = (c) => {
    setSearchQuery("");
    setSearchResults([]);
    if (c.type === "group") {
      navigate(`/chat?group=${c.user.id}`);
    } else {
      navigate(`/chat/${c.user.id}`);
    }
  };

  const startChat = (u) => {
    setSearchQuery("");
    setSearchResults([]);
    navigate(`/chat/${u.id}`);
  };

  const activeConv = conversations.find((c) =>
    (c.type === "group" && c.user.id === groupId) ||
    (c.type === "private" && c.user.id === userId)
  );
  const headerUser = activeConv?.user || (!isGroup ? peerUser : null);
  const activeName = headerUser
    ? (isGroup ? `# ${headerUser.first_name}` : `${headerUser.first_name} ${headerUser.last_name}`)
    : null;

  return (
    <div className="chat-layout card">
      <ConfirmDialog
        open={!!confirmDeleteId}
        title="Delete message"
        message="Delete this message? This cannot be undone."
        onConfirm={removeMessage}
        onCancel={() => setConfirmDeleteId(null)}
      />
      <div className="chat-sidebar">
        <div style={{ padding: "0 0.5rem 0.5rem" }}>
          <input
            placeholder="Search users..."
            value={searchQuery}
            onChange={(e) => searchUsers(e.target.value)}
            style={{ fontSize: "0.85rem" }}
          />
        </div>

        {searchQuery && searchResults.length > 0 && (
          <div style={{ borderBottom: "1px solid var(--border)", paddingBottom: "0.5rem", marginBottom: "0.5rem" }}>
            <div style={{ padding: "0 0.5rem", fontSize: "0.75rem", color: "var(--muted)", textTransform: "uppercase", marginBottom: "0.3rem" }}>Search Results</div>
            {searchResults.map((u) => (
              <div key={u.id} className="chat-contact" onClick={() => startChat(u)}>
                <div style={{ display: "flex", alignItems: "center", gap: "0.5rem" }}>
                  <Avatar path={u.avatar_path} size={28} />
                  <div>
                    <strong>{u.first_name} {u.last_name}</strong>
                    {u.nickname && <span className="meta" style={{ marginLeft: "0.3rem" }}>@{u.nickname}</span>}
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}

        {searchQuery && searchResults.length === 0 && (
          <p className="meta" style={{ padding: "0.5rem", textAlign: "center" }}>No users found</p>
        )}

        <div style={{ padding: "0 0.5rem", fontSize: "0.75rem", color: "var(--muted)", textTransform: "uppercase", letterSpacing: "0.04em", marginBottom: "0.3rem" }}>Conversations</div>
        {conversations.map((c) => (
          <div
            key={`${c.type}-${c.user.id}`}
            className={`chat-contact ${c.user.id === activeId ? "active" : ""}`}
            onClick={() => openConversation(c)}
          >
            <div style={{ display: "flex", alignItems: "center", gap: "0.5rem" }}>
              <Avatar path={c.user.avatar_path} size={32} />
              <div style={{ overflow: "hidden" }}>
                <strong>{c.type === "group" ? `# ${c.user.first_name}` : `${c.user.first_name} ${c.user.last_name}`}</strong>
                <p>{c.last_message || "No messages yet"}</p>
              </div>
            </div>
          </div>
        ))}
        {conversations.length === 0 && !searchQuery && <p className="meta" style={{ padding: "0.5rem", textAlign: "center" }}>No conversations yet</p>}
      </div>

      <div className="chat-window">
        {activeId ? (
          <>
            {headerUser && (
              <div style={{ padding: "0.5rem 0.75rem", borderBottom: "1px solid var(--border)", display: "flex", alignItems: "center", gap: "0.5rem", flexShrink: 0 }}>
                <Avatar path={headerUser.avatar_path} size={30} />
                <span style={{ fontWeight: 600, fontSize: "0.95rem" }}>{activeName}</span>
              </div>
            )}
            <div className="chat-messages">
              {messages.map((m, i) => {
                const own = m.sender_id === user?.id;
                return (
                  <div key={m.id || `temp-${i}`} className={`message-row ${own ? "own" : "other"}`}>
                    {own && m.id && editingId !== m.id && (
                      <div className="message-actions">
                        <button type="button" title="Edit" onClick={() => startEdit(m)}>✏️</button>
                        <button type="button" title="Delete" onClick={() => setConfirmDeleteId(m.id)}>🗑️</button>
                      </div>
                    )}
                    <div className={`message ${own ? "own" : "other"}`}>
                      {!own && (
                        <div style={{ fontSize: "0.7rem", marginBottom: 2, opacity: 0.7 }}>{m.sender?.first_name || ""}</div>
                      )}
                      {editingId === m.id ? (
                        <div style={{ display: "flex", flexDirection: "column", gap: "0.3rem", minWidth: 200 }}>
                          <textarea
                            autoFocus
                            rows={2}
                            maxLength={5000}
                            value={editingText}
                            onChange={(e) => setEditingText(e.target.value)}
                            onKeyDown={(e) => {
                              if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); saveEdit(); }
                              if (e.key === "Escape") setEditingId(null);
                            }}
                            style={{ resize: "none", fontSize: "0.875rem", maxHeight: 120, overflowY: "auto" }}
                          />
                          <div style={{ display: "flex", gap: "0.3rem", justifyContent: "flex-end" }}>
                            <button type="button" className="secondary" style={{ padding: "0.2rem 0.6rem", fontSize: "0.75rem" }} onClick={() => setEditingId(null)}>Cancel</button>
                            <button type="button" style={{ padding: "0.2rem 0.6rem", fontSize: "0.75rem" }} onClick={saveEdit}>Save</button>
                          </div>
                        </div>
                      ) : (
                        <>
                          <div>{m.content}</div>
                          {m.edited_at && <div style={{ fontSize: "0.65rem", opacity: 0.6, marginTop: 2 }}>(edited)</div>}
                        </>
                      )}
                    </div>
                  </div>
                );
              })}
              <div ref={bottomRef} />
            </div>
            {chatError && (
              <div style={{ padding: "0.5rem 0.75rem", background: "var(--danger-light)", color: "var(--danger)", fontSize: "0.85rem", borderRadius: "var(--radius-sm)", margin: "0.25rem 0" }}>
                {chatError}
              </div>
            )}
            <div style={{ position: "relative" }}>
              {showEmoji && (
                <div style={{
                  position: "absolute", bottom: "100%", left: 0, right: 0,
                  marginBottom: "0.4rem",
                  background: "var(--card)", border: "1px solid var(--border)",
                  borderRadius: "var(--radius)", padding: "0.5rem",
                  display: "grid", gridTemplateColumns: "repeat(auto-fill, minmax(36px, 1fr))", gap: "2px",
                  maxHeight: 180, overflowY: "auto", zIndex: 10, boxShadow: "var(--shadow-lg)",
                }}>
                  {EMOJI_LIST.map((e) => (
                    <button key={e} type="button" onClick={() => { setInput((p) => p + e); }}
                      style={{ background: "none", border: "none", fontSize: "1.25rem", cursor: "pointer", padding: "0.2rem", borderRadius: "6px", color: "inherit" }}
                      onMouseOver={(ev) => ev.target.style.background = "var(--card-hover)"}
                      onMouseOut={(ev) => ev.target.style.background = "none"}
                    >{e}</button>
                  ))}
                </div>
              )}
              <form onSubmit={send} style={{ display: "flex", alignItems: "flex-end", gap: "0.4rem", marginTop: "0.5rem" }}>
                <button type="button" className="secondary" onClick={() => setShowEmoji((v) => !v)}
                  style={{ padding: "0.5rem 0.6rem", fontSize: "1.15rem", flexShrink: 0 }}>😊</button>
                <textarea
                  ref={inputRef}
                  rows={1}
                  maxLength={5000}
                  value={input}
                  onChange={(e) => setInput(e.target.value)}
                  onKeyDown={(e) => {
                    if (e.key === "Enter" && !e.shiftKey) {
                      e.preventDefault();
                      send(e);
                    }
                  }}
                  placeholder="Type a message..."
                  style={{ flex: 1, resize: "none", maxHeight: 120, overflowY: "auto", lineHeight: 1.4 }}
                />
                <button type="submit">Send</button>
              </form>
            </div>
          </>
        ) : (
          <div style={{ display: "flex", flexDirection: "column", alignItems: "center", justifyContent: "center", height: "100%", color: "var(--muted)", gap: "0.5rem" }}>
            <svg width="48" height="48" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1" strokeLinecap="round" strokeLinejoin="round">
              <path d="M21 15a2 2 0 0 1-2 2H7l-4 4V5a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2z" />
            </svg>
            <p>Select a conversation or search for a user to start chatting</p>
          </div>
        )}
      </div>
    </div>
  );
}
