// Copyright 2026 GSID
// SPDX-License-Identifier: AGPL-3.0-only

// Prints the licenses of the packages the page is built with: those that the page needs to run
// (npm ls --omit=dev), and Tailwind CSS, whose base styles are in the page too.
import { execFileSync } from 'node:child_process'
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { join } from 'node:path'

const web = new URL('../web/', import.meta.url).pathname
const out = execFileSync('npm', ['ls', '--omit=dev', '--all', '--parseable'], { cwd: web, encoding: 'utf8' })
const dirs = new Set(out.split('\n').filter((d) => d && d.includes('node_modules')))
dirs.add(join(web, 'node_modules', 'tailwindcss'))

const seen = new Set()
for (const dir of [...dirs].sort()) {
  const pkg = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'))
  const id = `${pkg.name} ${pkg.version}`
  if (seen.has(id)) continue
  seen.add(id)
  const file = readdirSync(dir).find((f) => /^(licen[sc]e|copying)(\.|$)/i.test(f))
  console.log(`\n${'='.repeat(78)}\n\nThe page is built with ${id}${pkg.homepage ? `, ${pkg.homepage}` : ''}, with this license (${pkg.license ?? 'see below'}):\n`)
  console.log(file && existsSync(join(dir, file)) ? readFileSync(join(dir, file), 'utf8').trim() : `${pkg.license}, as its package.json says; it has no license file.`)
}
