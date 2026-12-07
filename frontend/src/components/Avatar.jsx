const API_BASE = import.meta.env.VITE_API_URL || "http://localhost:8080";

const DEFAULT_SVG = `data:image/svg+xml,${encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 120 120"><rect fill="#94a3b8" width="120" height="120" rx="60"/><circle cx="60" cy="45" r="20" fill="#e2e8f0"/><ellipse cx="60" cy="95" rx="35" ry="25" fill="#e2e8f0"/></svg>`)}`;

export function avatarSrc(path) {
  if (path) return `${API_BASE}/uploads/${path}`;
  return DEFAULT_SVG;
}

export default function Avatar({ path, size = 40, style = {} }) {
  return (
    <img
      src={avatarSrc(path)}
      alt="avatar"
      style={{
        width: size,
        height: size,
        borderRadius: "50%",
        objectFit: "cover",
        flexShrink: 0,
        ...style,
      }}
    />
  );
}
