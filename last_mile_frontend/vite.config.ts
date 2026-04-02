import { defineConfig } from 'vite'
import react from '@vitejs/plugin-react'
import tailwindcss from '@tailwindcss/vite'  // ← 추가

export default defineConfig({
  plugins: [
    react(),
    tailwindcss(),  // ← 추가
  ],
  server: {
    // 외부 도메인으로 dev 서버 접근 시 차단 방지
    allowedHosts: ['lastmilefe.njinu.kr'],
  },
})