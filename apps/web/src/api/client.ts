const base = import.meta.env.VITE_ORQFLOW_API_BASE ?? "";

type ErrorEnvelope = {
  error?:
    | string
    | {
        code?: string;
        message?: string;
      };
};

async function readError(response: Response): Promise<Error> {
  const text = await response.text();
  try {
    const payload = JSON.parse(text) as ErrorEnvelope;
    if (typeof payload.error === "string") {
      return new Error(payload.error);
    }
    if (payload.error?.message) {
      return new Error(payload.error.message);
    }
  } catch {
    return new Error(`${response.status} ${response.statusText}`);
  }
  return new Error(`${response.status} ${response.statusText}`);
}

export async function getJSON<T>(path: string): Promise<T> {
  const response = await fetch(base + path);
  if (!response.ok) {
    throw await readError(response);
  }
  return response.json() as Promise<T>;
}

export async function postJSON<T>(path: string, payload: unknown): Promise<T> {
  const response = await fetch(base + path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) {
    throw await readError(response);
  }
  return response.json() as Promise<T>;
}

export async function putJSON<T>(path: string, payload: unknown): Promise<T> {
  const response = await fetch(base + path, {
    method: "PUT",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(payload),
  });
  if (!response.ok) {
    throw await readError(response);
  }
  return response.json() as Promise<T>;
}
