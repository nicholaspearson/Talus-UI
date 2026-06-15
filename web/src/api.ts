// Minimal typed API client with CSRF handling and error normalization.

export class ApiError extends Error {
  status: number;
  code: string;

  constructor(status: number, code: string, message: string) {
    super(message);
    this.status = status;
    this.code = code;
  }
}

let csrfToken = "";

export function setCsrf(token: string) {
  csrfToken = token;
}

export type Notify = (kind: "unauthorized" | "not_configured") => void;
let notify: Notify | null = null;

export function onApiState(fn: Notify) {
  notify = fn;
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = {};
  if (body !== undefined) headers["Content-Type"] = "application/json";
  if (method !== "GET" && csrfToken) headers["X-CSRF-Token"] = csrfToken;

  const resp = await fetch(path, {
    method,
    headers,
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: "same-origin",
  });

  if (resp.status === 204) return undefined as T;

  const isJSON = resp.headers.get("Content-Type")?.includes("application/json");
  if (!resp.ok) {
    let code = "error";
    let message = `${resp.status} ${resp.statusText}`;
    if (isJSON) {
      try {
        const data = (await resp.json()) as { error?: { code?: string; message?: string } };
        code = data.error?.code ?? code;
        message = data.error?.message ?? message;
      } catch {
        // keep defaults
      }
    }
    if (resp.status === 401 && notify) notify("unauthorized");
    if (resp.status === 412 && notify) notify("not_configured");
    throw new ApiError(resp.status, code, message);
  }
  return (await resp.json()) as T;
}

export const api = {
  get: <T>(path: string) => request<T>("GET", path),
  post: <T>(path: string, body?: unknown) => request<T>("POST", path, body ?? {}),
  put: <T>(path: string, body?: unknown) => request<T>("PUT", path, body ?? {}),
};
