import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import wails from "@wailsio/runtime/plugins/vite";

export default defineConfig({
  plugins: [react(), wails("./bindings")],
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  // Leave the runtime's events import visible to the Wails plugin during HMR.
  optimizeDeps: { exclude: ["@wailsio/runtime"] },
  build: {
    target: ["es2022", "safari15.4"],
    rolldownOptions: {
      output: {
        codeSplitting: {
          groups: [
            { name: "react", test: /\/node_modules\/(?:react|react-dom|scheduler)\//, priority: 3 },
            { name: "controls", test: /\/node_modules\/(?:@ant-design|@rc-component|rc-[^/]+)\//, priority: 2 },
            { name: "antd", test: /\/node_modules\/antd\// },
          ],
        },
      },
    },
  },
});
