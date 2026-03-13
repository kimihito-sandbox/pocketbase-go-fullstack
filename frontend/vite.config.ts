import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  plugins: [tailwindcss()],
  build: {
    manifest: true,
    rollupOptions: {
      input: "src/main.ts",
    },
  },
  server: {
    origin: "http://localhost:5173",
  },
});
