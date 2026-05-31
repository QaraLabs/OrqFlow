import tailwindcss from "@tailwindcss/vite";
import { devtools } from "@tanstack/devtools-vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import viteReact from "@vitejs/plugin-react";
import { defineConfig } from "vite";

const modelerProxyTarget = process.env.ORQFLOW_MODELER_PROXY_TARGET;

const config = defineConfig({
  resolve: { tsconfigPaths: true },
  plugins: [
    devtools(),
    tailwindcss(),
    tanstackRouter({ target: "react", autoCodeSplitting: true }),
    viteReact(),
  ],
  server: {
    proxy: {
      ...(modelerProxyTarget ? { "/api/v1/modeler": modelerProxyTarget } : {}),
      "/api": "http://127.0.0.1:17400",
      "/healthz": "http://127.0.0.1:17400",
      "/readyz": "http://127.0.0.1:17400",
      "/metrics": "http://127.0.0.1:17400",
    },
  },
});

export default config;
