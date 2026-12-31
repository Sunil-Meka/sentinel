import { defineConfig } from "vite"

const port = Number(process.env.SENTINEL_PORT || 7474)
const backend = "http://127.0.0.1:" + port
export default defineConfig({
  build: {
    outDir: "static/app",
    emptyOutDir: true,
    rollupOptions: {
      onwarn(warning, warn) {
        // This client-only app has no React Server Components boundary.
        if (warning.code === "MODULE_LEVEL_DIRECTIVE" && warning.message.includes("use client")) return
        warn(warning)
      },
    },
  },
  server: {
    host: "127.0.0.1",
    strictPort: true,
    proxy: {
      "/api": {
        target: backend,
        changeOrigin: true,
        configure(proxy) {
          proxy.on("proxyReq", (req, original) => {
            if (original.headers.origin === "http://" + original.headers.host)
              req.setHeader("Origin", backend)
          })
        },
      },
    },
  },
})
