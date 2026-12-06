import { fileURLToPath } from 'node:url'
import { resolve, dirname } from 'node:path'
import { execFileSync } from 'node:child_process'
import { copyFileSync, existsSync, mkdirSync, rmSync, readFileSync } from 'node:fs'

const __dirname = dirname(fileURLToPath(import.meta.url))
const root = resolve(__dirname, '..')
const distDir = resolve(root, 'dist')
const pkg = JSON.parse(readFileSync(resolve(root, 'package.json'), 'utf8'))
const zipName = `jeff-board-extension-v${pkg.version}.zip`
const zipPath = resolve(root, zipName)
const publicDownloadPath = resolve(root, '..', 'public', 'jeff-board-extension.zip')
const distDownloadPath = resolve(root, '..', 'dist', 'jeff-board-extension.zip')

if (!existsSync(distDir)) {
  throw new Error('dist directory does not exist, run build first')
}
if (existsSync(zipPath)) {
  rmSync(zipPath, { force: true })
}

execFileSync('zip', ['-r', '-q', zipPath, '.'], { cwd: distDir, stdio: 'inherit' })
console.log('[Jeff-Board Extension] Packed:', zipPath)

for (const target of [publicDownloadPath, distDownloadPath]) {
  const dir = dirname(target)
  if (existsSync(dir)) {
    mkdirSync(dir, { recursive: true })
    copyFileSync(zipPath, target)
    console.log('[Jeff-Board Extension] Synced download:', target)
  }
}
