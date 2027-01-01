// Compares the types of this package with what the delivery API says it answers
// (docs/api/openapi.yaml) and with what it does answer.
import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import ts from 'typescript'
import { parse } from 'yaml'

const at = (path: string) => fileURLToPath(new URL(path, import.meta.url))

const TYPES = at('../src/types.ts')
const program = ts.createProgram([TYPES], { strict: true, exactOptionalPropertyTypes: true, target: ts.ScriptTarget.ES2023, types: [] })
const checker = program.getTypeChecker()
const exported = checker.getExportsOfModule(checker.getSymbolAtLocation(program.getSourceFile(TYPES)!)!)

/** A type that src/types.ts exports. */
export function typeNamed(name: string): ts.Type {
  const symbol = exported.find((s) => s.name === name)
  if (!symbol) throw new Error(`src/types.ts exports no ${name}`)
  return checker.getDeclaredTypeOfSymbol(symbol)
}

export interface Schema {
  $ref?: string
  type?: string
  enum?: string[]
  items?: Schema
  required?: string[]
  properties?: Record<string, Schema>
}

const schemas = (parse(readFileSync(at('../../../docs/api/openapi.yaml'), 'utf8')) as { components: { schemas: Record<string, Schema> } }).components.schemas

/** A copy of a schema of the API. */
export function schemaNamed(name: string): Schema {
  if (!schemas[name]) throw new Error(`openapi.yaml has no schema ${name}`)
  return structuredClone(schemas[name])
}

/** The type of a property when it is there. */
const typeOf = (p: ts.Symbol) => (isOptional(p) ? checker.getNonNullableType(checker.getTypeOfSymbol(p)) : checker.getTypeOfSymbol(p))
const isOptional = (p: ts.Symbol) => (p.flags & ts.SymbolFlags.Optional) !== 0
const words = (type: ts.Type) => (type.isUnion() ? type.types : [type]).map((t) => (t.isStringLiteral() ? t.value : '?')).sort()
const PRIMITIVES: Record<string, ts.TypeFlags> = {
  string: ts.TypeFlags.StringLike,
  integer: ts.TypeFlags.NumberLike,
  number: ts.TypeFlags.NumberLike,
  boolean: ts.TypeFlags.Boolean,
}

/** What differs between a schema and a type, a line for each. */
export function differences(schema: Schema, type: ts.Type, path: string): string[] {
  const s = schema.$ref ? schemaNamed(schema.$ref.split('/').at(-1)!) : schema
  const wrong = [`${path} is ${checker.typeToString(type)}, and the API says ${JSON.stringify(s.enum ?? s.type)}`]
  if (s.enum) return words(type).join() === [...s.enum].sort().join() ? [] : wrong
  if (s.type === 'array') return checker.isArrayType(type) ? differences(s.items ?? {}, checker.getTypeArguments(type as ts.TypeReference)[0]!, `${path}[]`) : wrong
  if (s.type === 'object') {
    // Page<Data> leaves the type of its data to the site.
    if (!s.properties) return type.flags & (ts.TypeFlags.Object | ts.TypeFlags.TypeParameter) ? [] : wrong
    const declared = new Map(type.getProperties().map((p) => [p.name, p]))
    return [...new Set([...Object.keys(s.properties), ...declared.keys()])].flatMap((name) => {
      const [property, one] = [s.properties![name], declared.get(name)]
      const here = `${path}.${name}`
      if (!one) return [`${here} is not in the type`]
      if (!property) return [`${here} is not in the API`]
      const required = s.required?.includes(name) ?? false
      return [
        ...(required === isOptional(one) ? [`${here} is ${required ? 'always' : 'not always'} there`] : []),
        ...differences(property, typeOf(one), here),
      ]
    })
  }
  // A schema without a type says only that there is something.
  return !s.type || type.flags & (PRIMITIVES[s.type] ?? 0) ? [] : wrong
}

/** Where an answer is not what the type says, a line for each. */
export function surprises(value: unknown, type: ts.Type, path: string): string[] {
  const wrong = [`${path} is ${JSON.stringify(value)}, and the type says ${checker.typeToString(type)}`]
  if (type.flags & (ts.TypeFlags.Unknown | ts.TypeFlags.TypeParameter)) return []
  if (checker.isArrayType(type)) {
    const of = checker.getTypeArguments(type as ts.TypeReference)[0]!
    return Array.isArray(value) ? value.flatMap((v, i) => surprises(v, of, `${path}[${i}]`)) : wrong
  }
  if (type.flags & ts.TypeFlags.Object) {
    if (typeof value !== 'object' || value === null || Array.isArray(value)) return wrong
    const declared = type.getProperties()
    const open = type.getStringIndexType() !== undefined
    const extra = open ? [] : Object.keys(value).filter((k) => !declared.some((p) => p.name === k))
    return [
      ...extra.map((k) => `${path}.${k} is not in the type`),
      ...declared.flatMap((p) => {
        const v = (value as Record<string, unknown>)[p.name]
        if (v === undefined) return isOptional(p) ? [] : [`${path}.${p.name} is missing`]
        return surprises(v, typeOf(p), `${path}.${p.name}`)
      }),
    ]
  }
  if (type.isUnion() && type.types.every((t) => t.isStringLiteral())) return words(type).includes(value as string) ? [] : wrong
  return checker.typeToString(type) === typeof value ? [] : wrong
}
