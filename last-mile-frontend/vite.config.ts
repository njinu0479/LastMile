import path from "node:path";
import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";
import tailwindcss from "@tailwindcss/vite";

const __dirname = path.dirname(fileURLToPath(import.meta.url));

export default defineConfig({
  // 리포 루트 `.env` 한 곳에서 VITE_* 로드 (last-mile-frontend/.env 불필요)
  envDir: path.resolve(__dirname, ".."),
  plugins: [
    react(),
    tailwindcss(), // ← 추가
  ],
  server: {
    // 외부 도메인으로 dev 서버 접근 시 차단 방지
    allowedHosts: ["lastmilefe.njinu.kr"],
  },
});
