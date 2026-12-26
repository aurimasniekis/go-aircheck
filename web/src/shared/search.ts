/** asList keeps a list in the address as "a,b". */
export const asList = (v: unknown) => (typeof v === 'string' && v ? v : undefined)
export const listOf = (v: string | undefined) => v?.split(',').filter(Boolean) ?? []
export const joined = (v: readonly string[]) => v.join(',') || undefined
export const asDay = (v: unknown) => (typeof v === 'string' && /^\d{4}-\d\d-\d\d$/.test(v) && !Number.isNaN(Date.parse(v)) ? v : undefined)
export const asFlag = (v: unknown) => (v === true || v === 'true' ? true : undefined)
/** An empty text or list is left out of a request. */
export const orNone = <T extends string>(v: readonly T[]) => (v.length ? [...v] : undefined)
