import { createContext, useContext, useEffect, useRef, useCallback } from "react";
import { useAuth } from "./AuthContext";

const API_BASE = import.meta.env.VITE_API_URL || "http://localhost:8080";
const WS_URL = `${API_BASE.replace(/^http/, "ws")}/api/ws`;

const WebSocketContext = createContext(null);

// One shared WebSocket for the whole app. The server wraps every frame in an
// envelope { type, payload }; components subscribe to the event types they care
// about (message, error, notification, post, post_updated, post_deleted,
// post_reaction, comment, comment_updated, comment_deleted, comment_reaction,
// group_post).
export function WebSocketProvider({ children }) {
  const { user } = useAuth();
  const userId = user?.id;
  const wsRef = useRef(null);
  const listenersRef = useRef(new Map());
  const reconnectRef = useRef(null);
  const viewingRef = useRef(null);

  useEffect(() => {
    if (!userId) return;
    let closed = false;

    const connect = () => {
      const socket = new WebSocket(WS_URL);
      wsRef.current = socket;
      socket.onopen = () => {
        // Re-announce the open conversation after (re)connecting so the
        // server keeps skipping notifications for it.
        if (viewingRef.current) socket.send(JSON.stringify(viewingRef.current));
      };
      socket.onmessage = (event) => {
        let evt;
        try {
          evt = JSON.parse(event.data);
        } catch {
          return;
        }
        if (!evt || !evt.type) return;
        const handlers = listenersRef.current.get(evt.type);
        if (handlers) [...handlers].forEach((h) => h(evt.payload));
      };
      socket.onclose = () => {
        if (wsRef.current === socket) wsRef.current = null;
        if (!closed) reconnectRef.current = setTimeout(connect, 3000);
      };
    };
    connect();

    return () => {
      closed = true;
      clearTimeout(reconnectRef.current);
      wsRef.current?.close();
      wsRef.current = null;
    };
  }, [userId]);

  const subscribe = useCallback((type, handler) => {
    let set = listenersRef.current.get(type);
    if (!set) {
      set = new Set();
      listenersRef.current.set(type, set);
    }
    set.add(handler);
    return () => set.delete(handler);
  }, []);

  const send = useCallback((obj) => {
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(obj));
      return true;
    }
    return false;
  }, []);

  // setViewing tells the server which conversation is on screen (so it skips
  // message notifications for it). Pass { receiver_id } or { group_id }, or
  // null when leaving the chat.
  const setViewing = useCallback((target) => {
    viewingRef.current = target ? { type: "viewing", ...target } : null;
    const ws = wsRef.current;
    if (ws && ws.readyState === WebSocket.OPEN) {
      ws.send(JSON.stringify(viewingRef.current || { type: "viewing" }));
    }
  }, []);

  return (
    <WebSocketContext.Provider value={{ subscribe, send, setViewing }}>
      {children}
    </WebSocketContext.Provider>
  );
}

export function useWebSocket() {
  return useContext(WebSocketContext);
}
