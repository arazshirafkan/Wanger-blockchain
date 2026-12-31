import react from "@vitejs/plugin-react";
import { defineConfig } from "vite";

// In production a web server passes /api and /faucet on (deploy/). Here Vite does it, for development and tests.
const strip = (prefix: string, target: string) => ({ [prefix]: { target, rewrite: (path: string) => path.slice(prefix.length) } });
const proxy = {
  ...strip("/api", process.env.GATEWAY ?? "http://127.0.0.1:8080"),
  ...strip("/faucet", process.env.FAUCET ?? "http://127.0.0.1:8081"),
};
export default defineConfig({ plugins: [react()], build: { target: "es2022", assetsInlineLimit: 0 }, server: { proxy }, preview: { proxy } });
