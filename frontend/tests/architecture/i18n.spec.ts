// @vitest-environment node
import { existsSync, readdirSync, readFileSync } from 'node:fs'
import { relative, resolve } from 'node:path'
import ts from 'typescript'
import { describe, expect, it } from 'vite-plus/test'
import { LOCALE_CODES } from '@/constants/language'
import { LOCALE_MESSAGES } from '@/locales'

const frontendRoot = resolve(process.cwd())
const sourceRoot = resolve(frontendRoot, 'src')

function listSourceFiles(folder: string): string[] {
  if (!existsSync(folder)) return []
  return readdirSync(folder, { withFileTypes: true }).flatMap((entry) => {
    if (entry.name.startsWith('.')) return []
    const full = resolve(folder, entry.name)
    if (entry.isDirectory()) return listSourceFiles(full)
    return full.endsWith('.ts') || full.endsWith('.vue') ? [full] : []
  })
}

function flattenMessages(
  obj: unknown,
  prefix = '',
  out: Map<string, string> = new Map(),
): Map<string, string> {
  if (!obj || typeof obj !== 'object') return out
  for (const [key, value] of Object.entries(obj as Record<string, unknown>)) {
    const fullKey = prefix ? `${prefix}.${key}` : key
    if (typeof value === 'string') {
      out.set(fullKey, value)
    } else if (value && typeof value === 'object') {
      flattenMessages(value, fullKey, out)
    }
  }
  return out
}

function extractPlaceholders(message: string): string[] {
  const names = new Set<string>()
  for (const match of message.matchAll(/\{([a-zA-Z0-9_]+)\}/g)) {
    if (match[1]) names.add(match[1])
  }
  return [...names].sort()
}

function extractScriptBlocks(file: string, raw: string): string[] {
  if (!file.endsWith('.vue')) return [raw]
  return [...raw.matchAll(/<script\b[^>]*>([\s\S]*?)<\/script>/gi)].map((m) => m[1] ?? '')
}

function extractTemplateBlock(file: string, raw: string): string {
  if (!file.endsWith('.vue')) return ''
  const match = raw.match(/<template\b[^>]*>([\s\S]*)<\/template>/i)
  return match?.[1] ?? ''
}

interface KeyUsage {
  file: string
  key: string
}

const KEY_PROPERTY_NAMES = new Set([
  'labelKey',
  'titleKey',
  'descriptionKey',
  'descKey',
  'placeholderKey',
  'tooltipKey',
])

function collectStaticKeyUsages(files: string[]): {
  staticUsages: KeyUsage[]
  dynamicPrefixes: KeyUsage[]
} {
  const staticUsages: KeyUsage[] = []
  const dynamicPrefixes: KeyUsage[] = []

  const scanTsCode = (relFile: string, code: string) => {
    const sf = ts.createSourceFile(relFile, code, ts.ScriptTarget.Latest, true)
    const visit = (node: ts.Node) => {
      if (
        ts.isCallExpression(node) &&
        ts.isIdentifier(node.expression) &&
        node.expression.text === 't'
      ) {
        const arg = node.arguments[0]
        if (arg && (ts.isStringLiteral(arg) || ts.isNoSubstitutionTemplateLiteral(arg))) {
          staticUsages.push({ file: relFile, key: arg.text })
        } else if (arg && ts.isTemplateExpression(arg)) {
          const head = arg.head.text
          if (head && head.includes('.')) {
            dynamicPrefixes.push({ file: relFile, key: head })
          }
        }
      }
      if (
        ts.isPropertyAssignment(node) &&
        ts.isIdentifier(node.name) &&
        KEY_PROPERTY_NAMES.has(node.name.text)
      ) {
        const init = node.initializer
        if (ts.isStringLiteral(init) || ts.isNoSubstitutionTemplateLiteral(init)) {
          staticUsages.push({ file: relFile, key: init.text })
        }
      }
      ts.forEachChild(node, visit)
    }
    visit(sf)
  }

  for (const file of files) {
    const relFile = relative(sourceRoot, file).replaceAll('\\', '/')
    if (relFile.startsWith('locales/') || relFile.startsWith('api/preview/fixtures/')) continue
    const raw = readFileSync(file, 'utf8')
    for (const block of extractScriptBlocks(file, raw)) {
      scanTsCode(relFile, block)
    }
    const tpl = extractTemplateBlock(file, raw)
    if (tpl) {
      for (const match of tpl.matchAll(/(?<![.\w$])t\(\s*(['"])([a-zA-Z0-9_.-]+)\1/g)) {
        if (match[2]) staticUsages.push({ file: relFile, key: match[2] })
      }
      for (const match of tpl.matchAll(/(?<![.\w$])t\(\s*`([a-zA-Z0-9_.-]+)\$\{/g)) {
        if (match[1] && match[1].includes('.')) {
          dynamicPrefixes.push({ file: relFile, key: match[1] })
        }
      }
    }
  }

  return { staticUsages, dynamicPrefixes }
}

describe('i18n locale parity and key references', () => {
  const flatByLocale = new Map(
    LOCALE_CODES.map((code) => [code, flattenMessages(LOCALE_MESSAGES[code])] as const),
  )
  const baseLocale = LOCALE_CODES[0]
  const baseMessages = flatByLocale.get(baseLocale)!

  it('all locale packs define identical non-empty keys and matching interpolation placeholders', () => {
    expect(baseMessages.size).toBeGreaterThan(0)

    for (const code of LOCALE_CODES) {
      const current = flatByLocale.get(code)!
      const missingInCurrent: string[] = []
      const extraInCurrent: string[] = []
      const emptyValues: string[] = []
      const placeholderMismatches: string[] = []

      for (const [key, baseVal] of baseMessages) {
        if (!current.has(key)) {
          missingInCurrent.push(key)
          continue
        }
        const curVal = current.get(key)!
        if (!curVal.trim()) {
          emptyValues.push(key)
          continue
        }
        const baseVars = extractPlaceholders(baseVal)
        const curVars = extractPlaceholders(curVal)
        if (baseVars.join(',') !== curVars.join(',')) {
          placeholderMismatches.push(
            `${key}: ${baseLocale}=[${baseVars.join(',')}] vs ${code}=[${curVars.join(',')}]`,
          )
        }
      }

      for (const key of current.keys()) {
        if (!baseMessages.has(key)) extraInCurrent.push(key)
      }

      expect(missingInCurrent, `missing keys in ${code}`).toEqual([])
      expect(extraInCurrent, `extra keys in ${code}`).toEqual([])
      expect(emptyValues, `empty values in ${code}`).toEqual([])
      expect(placeholderMismatches, `placeholder mismatches in ${code}`).toEqual([])
    }
  })

  it('every static t(...) call, *Key config literal, and dynamic key prefix resolves in locale dictionaries', () => {
    const files = listSourceFiles(sourceRoot)
    const { staticUsages, dynamicPrefixes } = collectStaticKeyUsages(files)
    const allKeys = [...baseMessages.keys()]

    expect(staticUsages.length).toBeGreaterThan(0)

    const missingKeys = staticUsages
      .filter((u) => !baseMessages.has(u.key))
      .map((u) => `${u.file}: ${u.key}`)
    expect(missingKeys, 'missing i18n keys referenced in src/').toEqual([])

    const orphanPrefixes = dynamicPrefixes
      .filter((u) => !allKeys.some((k) => k.startsWith(u.key)))
      .map((u) => `${u.file}: ${u.key}*`)
    expect(orphanPrefixes, 'dynamic i18n prefixes without matching dictionary keys').toEqual([])
  })
})
