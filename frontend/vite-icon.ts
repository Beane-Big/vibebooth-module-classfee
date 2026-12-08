import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { Resvg } from "@resvg/resvg-js";
import type { Plugin, ResolvedConfig } from "vite";

const source = fileURLToPath(new URL("../icon.svg", import.meta.url));

function read() {
  const svg = readFileSync(source, "utf8");
  if (/<text[\s>]/.test(svg)) throw new Error("icon.svg 里有 <text>，请先把文字转成路径");
  return svg;
}

function touchIcon(svg: string) {
  return new Resvg(svg, { fitTo: { mode: "width", value: 180 }, background: "#ffffff" }).render().asPng();
}

export default function moduleIcon(dir = ""): Plugin {
  let config: ResolvedConfig;
  const at = (name: string) => config.base + dir + name;
  return {
    name: "vibebooth-module-icon",
    configResolved(resolved) {
      config = resolved;
    },
    configureServer(server) {
      server.watcher.add(source);
      server.middlewares.use((req, res, next) => {
        const path = req.url?.split("?")[0];
        if (path === at("icon.svg")) {
          res.setHeader("Content-Type", "image/svg+xml");
          res.end(read());
        } else if (path === at("apple-touch-icon.png")) {
          res.setHeader("Content-Type", "image/png");
          res.end(touchIcon(read()));
        } else {
          next();
        }
      });
    },
    buildStart() {
      this.addWatchFile(source);
    },
    generateBundle() {
      const svg = read();
      this.emitFile({ type: "asset", fileName: dir + "icon.svg", source: svg });
      this.emitFile({ type: "asset", fileName: dir + "apple-touch-icon.png", source: touchIcon(svg) });
    },
    transformIndexHtml() {
      return [
        { tag: "link", attrs: { rel: "icon", type: "image/svg+xml", href: at("icon.svg") }, injectTo: "head" },
        { tag: "link", attrs: { rel: "apple-touch-icon", href: at("apple-touch-icon.png") }, injectTo: "head" },
      ];
    },
  };
}
