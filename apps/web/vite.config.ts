import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";
import { tanstackRouter } from "@tanstack/router-plugin/vite";
import { fileURLToPath } from "node:url";

const srcPath = fileURLToPath(new URL("./src", import.meta.url));

export default defineConfig({
  plugins: [
    tanstackRouter({
      target: "react",
      autoCodeSplitting: true,
    }),
    react(),
    tailwindcss(),
  ],
  resolve: {
    alias: {
      "@": srcPath,
    },
  },
  server: {
    proxy: {
      "/api": "http://127.0.0.1:17400",
      "/healthz": "http://127.0.0.1:17400",
      "/readyz": "http://127.0.0.1:17400",
      "/metrics": "http://127.0.0.1:17400",
    },
    port: 5173,
  },
});
