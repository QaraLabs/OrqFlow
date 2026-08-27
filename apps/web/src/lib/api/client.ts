const baseURL = import.meta.env.VITE_ORQFLOW_API_BASE ?? "";
const CONTROL_TOKEN_STORAGE_KEY = "orqflow.controlToken";

type ErrorEnvelope = {
  error?:
    | string
    | {
        code?: string;
        message?: string;
      };
};

type RequestOptions = {
  signal?: AbortSignal;
  params?: Record<string, string | number | boolean | undefined>;
};

function requestURL(path: string, params?: RequestOptions["params"]) {
  const url = new URL(path, baseURL || globalThis.location.origin);
  for (const [key, value] of Object.entries(params ?? {})) {
    if (value !== undefined) url.searchParams.set(key, String(value));
  }
  return url;
}

async function request<T>(
  path: string,
  method: string,
  body?: unknown,
  options?: RequestOptions,
): Promise<{ data: T }> {
  const token = getControlToken();
  const response = await fetch(requestURL(path, options?.params), {
    method,
    signal: options?.signal,
    headers: {
      "Content-Type": "application/json",
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
  });

  let data: unknown;
  try {
    data = await response.json();
  } catch {
    data = undefined;
  }

  if (!response.ok) {
    const payload = data as ErrorEnvelope | undefined;
    if (typeof payload?.error === "string") throw new Error(payload.error);
    if (payload?.error?.message) throw new Error(payload.error.message);
    throw new Error(
      response.statusText || `Request failed (${response.status})`,
    );
  }

  return { data: data as T };
}

export const api = {
  get<T = unknown>(path: string, options?: RequestOptions) {
    return request<T>(path, "GET", undefined, options);
  },
  post<T = unknown>(path: string, body?: unknown, options?: RequestOptions) {
    return request<T>(path, "POST", body, options);
  },
};

export function getControlToken() {
  try {
    return globalThis.localStorage.getItem(CONTROL_TOKEN_STORAGE_KEY) ?? "";
  } catch {
    return "";
  }
}

export function setControlToken(token: string) {
  try {
    const trimmed = token.trim();
    if (trimmed) {
      globalThis.localStorage.setItem(CONTROL_TOKEN_STORAGE_KEY, trimmed);
    } else {
      globalThis.localStorage.removeItem(CONTROL_TOKEN_STORAGE_KEY);
    }
  } catch {
    // Ignore storage errors in restricted or privacy-sensitive environments.
  }
}

export function clearControlToken() {
  setControlToken("");
}
