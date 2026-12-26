// Writes reference/api.md from api/openapi.yaml before every build. It is not
// committed, so it cannot be out of date.
import fs from 'node:fs'
import path from 'node:path'
import { parse } from 'yaml'

const root = path.resolve(import.meta.dirname, '..', '..')
const spec = parse(fs.readFileSync(path.join(root, 'api', 'openapi.yaml'), 'utf8'))
const groups = new Map()
let total = 0
for (const [address, methods] of Object.entries(spec.paths))
  for (const [method, op] of Object.entries(methods)) {
    if (!op.operationId) continue
    const tag = op.tags?.[0] ?? 'Other'
    if (!groups.has(tag)) groups.set(tag, [])
    groups.get(tag).push(`| \`${method.toUpperCase()}\` | \`${address}\` | ${(op.summary ?? '').replaceAll('|', '\\|').replaceAll('<', '&lt;')} | \`${op.operationId}\` |`)
    total++
  }
const page = [
  '---\neditLink: false\n---\n\n# HTTP API\n',
  `The ${total} operations below \`/api/v1\`. The shapes of requests and answers are in`,
  'the OpenAPI document, [`api/openapi.yaml`](https://github.com/aurimasniekis/go-aircheck/blob/main/api/openapi.yaml);',
  'your server has the same at `/api/v1/openapi.json`. [Integrations](../integrations.md)',
  'says how to sign in, and [MCP](../mcp.md) which of them assistants can use.\n',
]
for (const tag of [...groups.keys()].sort()) page.push(`## ${tag}\n`, '| | Address | What it does | Name |', '| --- | --- | --- | --- |', ...groups.get(tag).sort(), '')
fs.writeFileSync(path.join(root, 'docs', 'reference', 'api.md'), page.join('\n'))
console.log(`reference/api.md: ${total} operations`)
