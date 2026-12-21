/** A deep, plain copy of JSON data such as a document body. structuredClone
 *  throws a DataCloneError on a Vue proxy, and toRaw() unwraps only the outer
 *  one, while a body being edited can hold proxies at any depth. */
export function cloneJson<T>(value: T): T {
  return JSON.parse(JSON.stringify(value)) as T
}
