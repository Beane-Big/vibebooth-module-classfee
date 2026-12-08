import { defineConfig, type Plugin } from "vite";
import react from "@vitejs/plugin-react";
import moduleIcon from "./vite-icon";

export default defineConfig({
  base: "/apps/classfee/",
  plugins: [react(), moduleIcon(), sharePage()],
  server: {
    proxy: {
      "/api": process.env.VB_API ?? "http://localhost:8080",
    },
  },
});

function sharePage(): Plugin {
  return {
    name: "classfee-share-page",
    configureServer(server) {
      server.middlewares.use((req, _res, next) => {
        if (/^\/apps\/classfee\/s\/[\w-]+\/?(\?.*)?$/.test(req.url ?? "")) {
          req.url = "/apps/classfee/s/index.html";
        }
        next();
      });
    },
  };
}
