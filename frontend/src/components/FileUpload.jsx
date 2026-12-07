import { useRef } from "react";

export default function FileUpload({ file, onChange, onRemove, mini = false }) {
  const ref = useRef(null);

  const handleChange = (e) => {
    const f = e.target.files[0];
    if (f) onChange(f);
  };

  if (mini) {
    return (
      <div style={{ display: "flex", alignItems: "center", gap: "0.4rem" }}>
        {file ? (
          <div style={{ display: "flex", alignItems: "center", gap: "0.4rem", fontSize: "0.82rem" }}>
            <span style={{ color: "var(--text-secondary)" }}>{file.name.length > 20 ? file.name.slice(0, 17) + "..." : file.name}</span>
            <button type="button" className="secondary" style={{ padding: "0.1rem 0.35rem", fontSize: "0.72rem" }} onClick={() => { onRemove(); if (ref.current) ref.current.value = ""; }}>✕</button>
          </div>
        ) : (
          <div className="file-upload-mini" onClick={() => ref.current?.click()}>
            <svg width="14" height="14" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
              <rect x="3" y="3" width="18" height="18" rx="2" ry="2" /><circle cx="8.5" cy="8.5" r="1.5" /><polyline points="21 15 16 10 5 21" />
            </svg>
            Image
          </div>
        )}
        <input ref={ref} type="file" accept="image/jpeg,image/png,image/gif" onChange={handleChange} style={{ display: "none" }} />
      </div>
    );
  }

  return (
    <div className="file-upload-area" onClick={() => ref.current?.click()}>
      {file ? (
        <div style={{ display: "flex", alignItems: "center", gap: "0.6rem" }}>
          <svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="var(--success)" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round">
            <path d="M22 11.08V12a10 10 0 1 1-5.93-9.14" /><polyline points="22 4 12 14.01 9 11.01" />
          </svg>
          <span style={{ fontSize: "0.875rem", color: "var(--text)" }}>{file.name}</span>
          <span style={{ fontSize: "0.75rem", color: "var(--muted)" }}>({(file.size / 1024).toFixed(1)} KB)</span>
          <button type="button" className="secondary" style={{ marginLeft: "auto", padding: "0.2rem 0.5rem", fontSize: "0.78rem" }} onClick={(e) => { e.stopPropagation(); onRemove(); if (ref.current) ref.current.value = ""; }}>
            Remove
          </button>
        </div>
      ) : (
        <div style={{ textAlign: "center", padding: "0.25rem" }}>
          <svg width="24" height="24" viewBox="0 0 24 24" fill="none" stroke="var(--muted)" strokeWidth="1.5" strokeLinecap="round" strokeLinejoin="round">
            <rect x="3" y="3" width="18" height="18" rx="2" ry="2" /><circle cx="8.5" cy="8.5" r="1.5" /><polyline points="21 15 16 10 5 21" />
          </svg>
          <p style={{ margin: "0.2rem 0 0", fontSize: "0.82rem", color: "var(--muted)" }}>Click to add image (JPEG, PNG, GIF)</p>
        </div>
      )}
      <input ref={ref} type="file" accept="image/jpeg,image/png,image/gif" onChange={handleChange} style={{ display: "none" }} />
    </div>
  );
}
