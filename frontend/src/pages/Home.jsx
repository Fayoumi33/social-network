import { useEffect, useState } from "react";
import { apiFetch } from "../api/client";
import PostCard from "../components/PostCard";
import useLivePosts from "../hooks/useLivePosts";

export default function Home() {
  const [posts, setPosts] = useState([]);
  const [loading, setLoading] = useState(true);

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

  useEffect(() => {
    load();
  }, []);

  useLivePosts(setPosts);

  return (
    <div>
      <h2>Feed</h2>
      {loading ? (
        <p>Loading...</p>
      ) : (
        <div className="feed">
          {posts.map((p) => (
            <PostCard key={p.id} post={p} onRefresh={load} />
          ))}
          {posts.length === 0 && <p>No posts to show.</p>}
        </div>
      )}
    </div>
  );
}
