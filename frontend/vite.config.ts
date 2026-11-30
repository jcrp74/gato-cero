import { defineConfig } from "vite";

export default defineConfig({
  base: "./",
  build: {
    outDir: "../cmd/gato-cara/dist",
    emptyOutDir: true,
    target: "es2022",
  },
});
