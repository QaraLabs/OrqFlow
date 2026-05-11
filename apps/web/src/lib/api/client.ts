import xior, { isXiorError } from "xior";

const baseURL = import.meta.env.VITE_ORQFLOW_API_BASE ?? "";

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
