import { useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { apiFetch, apiPost, apiDelete } from "../api/client";
import { useWebSocket } from "../context/WebSocketContext";

const MESSAGE_TYPES = ["message", "group_message"];

export default function NotificationBell() {
  const { subscribe } = useWebSocket();
  const [notifications, setNotifications] = useState([]);
  const [open, setOpen] = useState(false);
  const [followBackId, setFollowBackId] = useState(null);
  const navigate = useNavigate();

  const load = async () => {
    try {
      const data = await apiFetch("/api/notifications");
      setNotifications(data || []);
    } catch {
      setNotifications([]);
    }
  };

  useEffect(() => {
    load();
    // Real-time pushes; the slow interval is only a fallback for reconnect gaps.
    const unsub = subscribe("notification", (n) => {
      setNotifications((prev) => (prev.some((x) => x.id === n.id) ? prev : [n, ...prev]));
    });
    const id = setInterval(load, 60000);
    return () => {
      unsub();
      clearInterval(id);
    };
  }, [subscribe]);

  const markRead = async (id) => {
    await apiPost(`/api/notifications/${id}/read`);
    setNotifications((prev) => prev.map((n) => (n.id === id ? { ...n, is_read: true } : n)));
  };

  const followBack = async (userId) => {
    await apiPost(`/api/users/${userId}/follow`);
    load();
  };

  const acceptFollow = async (n) => {
    const res = await apiPost(`/api/followers/${n.related_id}/accept`);
    markRead(n.id);
    if (res.can_follow_back && res.follower_id) {
      setFollowBackId(res.follower_id);
    }
    load();
  };
  const declineFollow = async (n) => {
    await apiPost(`/api/followers/${n.related_id}/decline`);
    markRead(n.id);
    load();
  };
  const acceptGroupInvitation = async (n) => {
    await apiPost(`/api/group-invitations/${n.related_id}/accept`);
    markRead(n.id);
    load();
  };
  const declineGroupInvitation = async (n) => {
    await apiPost(`/api/group-invitations/${n.related_id}/decline`);
    markRead(n.id);
    load();
  };
  const acceptGroupRequest = async (n) => {
    await apiPost(`/api/group-requests/${n.related_id}/accept`);
    markRead(n.id);
    load();
  };
  const declineGroupRequest = async (n) => {
    await apiPost(`/api/group-requests/${n.related_id}/decline`);
    markRead(n.id);
    load();
  };

  const openChat = (n) => {
    markRead(n.id);
    setOpen(false);
    if (n.type === "group_message") {
      navigate(`/chat?group=${n.related_id}`);
    } else {
      navigate(`/chat/${n.related_id}`);
    }
  };

  const unread = notifications.filter((n) => !n.is_read && !MESSAGE_TYPES.includes(n.type)).length;
  const unreadMessages = notifications.filter((n) => !n.is_read && MESSAGE_TYPES.includes(n.type)).length;

  const renderActions = (n) => {
    if (n.is_read) return null;
    const btnStyle = { padding: "0.3rem 0.7rem", fontSize: "0.78rem", borderRadius: "6px" };
    const pair = (onAccept, onDecline) => (
      <div style={{ display: "flex", gap: "0.4rem", marginTop: "0.4rem" }}>
        <button style={btnStyle} onClick={onAccept}>Accept</button>
        <button className="secondary" style={btnStyle} onClick={onDecline}>Decline</button>
      </div>
    );
    switch (n.type) {
      case "follow_request": return pair(() => acceptFollow(n), () => declineFollow(n));
      case "group_invitation": return pair(() => acceptGroupInvitation(n), () => declineGroupInvitation(n));
      case "group_request": return pair(() => acceptGroupRequest(n), () => declineGroupRequest(n));
      case "message":
      case "group_message": return (
        <button style={{ ...btnStyle, marginTop: "0.4rem" }} onClick={() => openChat(n)}>
          Open chat
        </button>
      );
      default: return (
        <button className="secondary" style={{ ...btnStyle, marginTop: "0.4rem" }} onClick={() => markRead(n.id)}>
          Dismiss
        </button>
      );
    }
  };

  return (
    <div className="notif-wrapper">
      <button className="notif-btn" onClick={() => setOpen((v) => !v)} title="Notifications">
        <svg viewBox="0 0 24 24">
          <path d="M18 8A6 6 0 0 0 6 8c0 7-3 9-3 9h18s-3-2-3-9" />
          <path d="M13.73 21a2 2 0 0 1-3.46 0" />
        </svg>
        {unread > 0 && <span className="notif-badge">{unread > 9 ? "9+" : unread}</span>}
        {unreadMessages > 0 && <span className="notif-badge msg">{unreadMessages > 9 ? "9+" : unreadMessages}</span>}
      </button>

      {open && (
        <>
          <div style={{ position: "fixed", inset: 0, zIndex: 199 }} onClick={() => setOpen(false)} />
          <div className="notif-dropdown">
            <div className="notif-header" style={{ display: "flex", justifyContent: "space-between", alignItems: "center" }}>
              <span>Notifications</span>
              {notifications.length > 0 && (
                <button className="secondary" style={{ padding: "0.2rem 0.5rem", fontSize: "0.75rem" }} onClick={async () => { await apiDelete("/api/notifications"); setNotifications([]); }}>
                  Clear all
                </button>
              )}
            </div>
            {followBackId && (
              <div className="notif-item unread">
                <p>Follow back this user?</p>
                <div style={{ display: "flex", gap: "0.4rem", marginTop: "0.4rem" }}>
                  <button style={{ padding: "0.3rem 0.7rem", fontSize: "0.78rem" }} onClick={() => { followBack(followBackId); setFollowBackId(null); }}>Follow Back</button>
                  <button className="secondary" style={{ padding: "0.3rem 0.7rem", fontSize: "0.78rem" }} onClick={() => setFollowBackId(null)}>Skip</button>
                </div>
              </div>
            )}
            {notifications.length === 0 && !followBackId && (
              <div className="notif-empty">No notifications yet</div>
            )}
            {notifications.map((n) => (
              <div key={n.id} className={`notif-item ${n.is_read ? "" : "unread"} ${MESSAGE_TYPES.includes(n.type) ? "message" : ""}`}>
                <p>{MESSAGE_TYPES.includes(n.type) ? "💬 " : ""}{n.message}</p>
                <span className="meta">{new Date(n.created_at).toLocaleString()}</span>
                {renderActions(n)}
              </div>
            ))}
          </div>
        </>
      )}
    </div>
  );
}
