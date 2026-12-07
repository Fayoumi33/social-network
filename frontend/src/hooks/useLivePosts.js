import { useEffect } from "react";
import { useWebSocket } from "../context/WebSocketContext";

// Keeps a post list in sync with live WebSocket events.
// `filter` (optional) decides whether a newly created post belongs in this list.
export default function useLivePosts(setPosts, filter) {
  const { subscribe } = useWebSocket();

  useEffect(() => {
    const unsubs = [
      subscribe("post", (p) => {
        if (filter && !filter(p)) return;
        setPosts((prev) => (prev.some((x) => x.id === p.id) ? prev : [p, ...prev]));
      }),
      subscribe("post_updated", (p) =>
        setPosts((prev) => prev.map((x) => (x.id === p.post_id ? { ...x, content: p.content } : x)))
      ),
      subscribe("post_deleted", (p) =>
        setPosts((prev) => prev.filter((x) => x.id !== p.post_id))
      ),
      subscribe("post_reaction", (p) =>
        setPosts((prev) =>
          prev.map((x) =>
            x.id === p.post_id
              ? { ...x, like_count: p.like_count, dislike_count: p.dislike_count }
              : x
          )
        )
      ),
    ];
    return () => unsubs.forEach((u) => u());
  }, [subscribe, setPosts, filter]);
}
