// Node ESM loader for the item 686 repro tests (frontend/user).
// Vite 在构建期做四件 Node ESM 不容许的事，这里在运行时补齐：
//   1. 无扩展名相对导入 → 试 `.ts`，目录导入 → 试 `index.ts`
//   2. 裸 JSON 导入 → 以 ESM default export 提供
//   3. `import.meta.env` 在 Node 下不存在 → 注入 polyfill
// 配合 `node --experimental-strip-types --loader ./tests/loader.mjs` 使用。
import { readFile } from 'node:fs/promises'
import { pathToFileURL, fileURLToPath } from 'node:url'
import { existsSync, statSync } from 'node:fs'
import path from 'node:path'

function parentDir(context) {
  if (!context.parentURL) return process.cwd()
  if (context.parentURL.startsWith('file:')) {
    return path.dirname(fileURLToPath(context.parentURL))
  }
  return path.dirname(decodeURIComponent(new URL(context.parentURL).pathname))
}

export async function resolve(specifier, context, nextResolve) {
  try {
    return await nextResolve(specifier, context)
  } catch (err) {
    if (!specifier.startsWith('.') && !specifier.startsWith('/')) throw err
    const joined = specifier.startsWith('/')
      ? specifier
      : path.resolve(parentDir(context), specifier)
    for (const c of [joined + '.ts', path.join(joined, 'index.ts')]) {
      if (existsSync(c) && statSync(c).isFile()) {
        return { url: pathToFileURL(c).href, shortCircuit: true }
      }
    }
    throw err
  }
}

const ENV_PRELUDE = "if (typeof globalThis.__VITE_ENV__ === 'undefined') globalThis.__VITE_ENV__ = {};\ntry { if (!('env' in import.meta)) import.meta.env = globalThis.__VITE_ENV__; } catch {}\n"

export async function load(url, context, nextLoad) {
  if (url.endsWith('.json')) {
    const source = await readFile(new URL(url), 'utf8')
    return { format: 'module', source: `export default ${source}`, shortCircuit: true }
  }
  const r = await nextLoad(url, context)
  if (r.source && String(r.source).includes('import.meta.env')) {
    return { ...r, source: ENV_PRELUDE + String(r.source) }
  }
  return r
}
