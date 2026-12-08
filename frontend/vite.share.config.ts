import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import moduleIcon from "./vite-icon";

// 公示分享页单独构建：网关只对 /apps/classfee/s/ 不要求登录，页面、脚本和图标全部放在 s/ 下。
export default defineConfig({
  base: "/apps/classfee/",
  plugins: [react(), moduleIcon("s/")],
  build: {
    emptyOutDir: false,
    assetsDir: "s/assets",
    rollupOptions: { input: "s/index.html" },
  },
});
