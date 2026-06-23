import xior, { isXiorError } from "xior";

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

export const api = xior.create({
  baseURL,
  headers: {
    "Content-Type": "application/json",
  },
});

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

api.interceptors.request.use((config) => {
  const token = getControlToken();
  if (token) {
    config.headers.Authorization = `Bearer ${token}`;
  } else {
    delete config.headers.Authorization;
  }
  return config;
});

api.interceptors.response.use(
  (response) => response,
  (error) => {
    if (!isXiorError(error)) {
      throw error;
    }

    const payload = error.response?.data as ErrorEnvelope | undefined;
    if (typeof payload?.error === "string") {
      throw new Error(payload.error);
    }
    if (payload?.error?.message) {
      throw new Error(payload.error.message);
    }

    throw error;
  },
);
