import { defineConfig } from "vite";
import tailwindcss from "@tailwindcss/vite";

export default defineConfig({
  base: "/static/",
  plugins: [tailwindcss()],
  publicDir: "public",
  build: {
    outDir: "dist",
    emptyOutDir: true,
    rollupOptions: {
      onwarn(warning, warn) {
        if (warning.code === "EVAL" && String(warning.id || "").includes("htmx")) return;
        warn(warning);
      },
      input: "src/main.js",
      output: {
        entryFileNames: "assets/app.js",
        chunkFileNames: "assets/[name].js",
        assetFileNames: (info) =>
          info.name && info.name.endsWith(".css") ? "assets/app.css" : "assets/[name][extname]"
      }
    }
  }
});
