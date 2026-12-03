// Isolated visual harness; no Wails backend and no real data access.
import { createServer } from '../../frontend/node_modules/vite/dist/node/index.js'
import react from '../../frontend/node_modules/@vitejs/plugin-react/dist/index.js'
import tailwindcss from '../../frontend/node_modules/@tailwindcss/vite/dist/index.mjs'
import { fileURLToPath } from 'node:url'
import path from 'node:path'

const repository = fileURLToPath(new URL('../../', import.meta.url))
const directory = fileURLToPath(new URL('./', import.meta.url))
const server = await createServer({
  configFile: false,
  root: repository,
  server: {
    host: '127.0.0.1',
    port: 9246,
    strictPort: true,
    watch: { ignored: ['**/.plan/**', '**/screenshot/**', '**/bin/**'] },
  },
  resolve: {
    alias: ['react', 'react-dom', 'i18next', 'react-i18next'].map((name) => ({
      find: name,
      replacement: path.join(repository, 'frontend/node_modules', name),
    })),
  },
  plugins: [
    {
      name: 'review-backend-stubs',
      enforce: 'pre',
      resolveId(source) {
        if (source === '@wailsio/runtime')
          return path.join(directory, 'runtime.ts')
      },
      load(id) {
        if (
          id.replaceAll('\\', '/').endsWith('/frontend/src/Utils/Api/index.ts')
        ) {
          return `export * from '/migration-mygo/legacy-review/api.ts'`
        }
      },
    },
    react(),
    tailwindcss(),
  ],
})
await server.listen()
console.log(
  'Legacy component review: http://127.0.0.1:9246/migration-mygo/legacy-review/index.html',
)
