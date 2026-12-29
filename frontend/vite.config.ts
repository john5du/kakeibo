import { createHash } from "node:crypto";
import { defineConfig, type Plugin } from "vite";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import tailwindcss from "@tailwindcss/vite";
import { fileURLToPath, URL } from "node:url";
import { generateServiceWorkerSource } from "./src/lib/pwa/sw-builder.ts";

function kakeiboPwaPlugin(): Plugin {
  return {
    name: "kakeibo-pwa-sw",
    apply: "build",
    generateBundle(_, bundle) {
      const assetPaths: string[] = [];
      const hash = createHash("sha256");

      for (const fileName of Object.keys(bundle).sort()) {
        if (fileName.endsWith(".map") || fileName === "sw.js") continue;
        const output = bundle[fileName];
        assetPaths.push(fileName);
        hash.update(fileName);
        hash.update("\0");
        if (output.type === "chunk") {
          hash.update(output.code);
        } else {
          hash.update(output.source);
        }
        hash.update("\n");
      }

      const source = generateServiceWorkerSource({
        assetPaths,
        fingerprintSeed: hash.digest("hex")
      });

      this.emitFile({
        type: "asset",
        fileName: "sw.js",
        source
      });
    }
  };
}

export default defineConfig({
  plugins: [tailwindcss(), svelte(), kakeiboPwaPlugin()],
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url))
    }
  },
  server: {
    host: "127.0.0.1",
    port: 3310,
    strictPort: true
  },
  build: {
    outDir: "out",
    emptyOutDir: true
  }
});
