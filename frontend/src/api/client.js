const API_BASE = import.meta.env.VITE_API_URL || "http://localhost:8080";

export async function apiFetch(path, options = {}) {
  const url = `${API_BASE}${path}`;
  const res = await fetch(url, {
    ...options,
    credentials: "include",
    headers: {
      ...(options.headers || {}),
    },
  });

  let data = null;
  const text = await res.text();
  if (text) {
    try {
      data = JSON.parse(text);
    } catch {
      data = { error: text };
    }
  }

  if (!res.ok) {
    const err = new Error(data?.error || `HTTP ${res.status}`);
    err.status = res.status;
    err.data = data;
    throw err;
  }

  return data;
}

export function apiPost(path, body) {
  const isForm = body instanceof FormData;
  const options = {
    method: "POST",
    body: isForm ? body : JSON.stringify(body),
  };
  if (!isForm) {
    options.headers = { "Content-Type": "application/json" };
  }
  return apiFetch(path, options);
}

export function apiPut(path, body) {
  const isForm = body instanceof FormData;
  const options = {
    method: "PUT",
    body: isForm ? body : JSON.stringify(body),
  };
  if (!isForm) {
    options.headers = { "Content-Type": "application/json" };
  }
  return apiFetch(path, options);
}

export function apiDelete(path) {
  return apiFetch(path, { method: "DELETE" });
}
