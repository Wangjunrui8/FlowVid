const API_BASE = (import.meta.env.VITE_API_BASE as string | undefined) ?? "/api";

type JsonValue = string | number | boolean | null | JsonValue[] | { [key: string]: JsonValue };

function buildHeaders(userId?: string, extra?: Record<string, string>) {
  const headers: Record<string, string> = {
    "Content-Type": "application/json",
    ...extra,
  };
  if (userId) {
    headers["X-User-Id"] = userId;
  }
  return headers;
}

async function parseJSON<T>(response: Response): Promise<T | null> {
  const text = await response.text();
  if (!text) return null;
  return JSON.parse(text) as T;
}

async function apiRequest<T>(
  path: string,
  options: RequestInit = {},
  userId?: string,
): Promise<T> {
  const response = await fetch(`${API_BASE}${path}`, {
    ...options,
    headers: buildHeaders(userId, options.headers as Record<string, string>),
  });
  const data = await parseJSON<JsonValue>(response);
  if (!response.ok) {
    const message =
      data && typeof data === "object" && "error" in data
        ? String((data as { error: string }).error)
        : `Request failed: ${response.status}`;
    throw new Error(message);
  }
  return data as T;
}

export function apiGet<T>(path: string, userId?: string) {
  return apiRequest<T>(path, { method: "GET" }, userId);
}

export function apiPost<T>(path: string, body?: JsonValue, userId?: string) {
  return apiRequest<T>(
    path,
    {
      method: "POST",
      body: body ? JSON.stringify(body) : undefined,
    },
    userId,
  );
}

export function apiPut<T>(path: string, body?: JsonValue, userId?: string) {
  return apiRequest<T>(
    path,
    {
      method: "PUT",
      body: body ? JSON.stringify(body) : undefined,
    },
    userId,
  );
}

export function apiPatch<T>(path: string, body?: JsonValue, userId?: string) {
  return apiRequest<T>(
    path,
    {
      method: "PATCH",
      body: body ? JSON.stringify(body) : undefined,
    },
    userId,
  );
}
