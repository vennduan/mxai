// Minimal @unhead/vue shim for Node tests.
//
// The real useHead() requires a Vue app / provide context. Store setup code
// (src/stores/app.ts) calls useHead() at the top level, which crashes under
// `node --test` where there is no mounted app. The router-level auth tests only
// care about which route a navigation lands on, not <head> content, so the
// loader maps '@unhead/vue' and '@unhead/vue/client' here.
export const useHead = (input) => {
  // Tests asserting on <head> content read globalThis.__UNHEAD_ENTRIES__: the shim
  // records each useHead() input object; its computed getters are callable without
  // a mounted Vue app.
  if (input && typeof globalThis !== 'undefined') {
    if (!Array.isArray(globalThis.__UNHEAD_ENTRIES__)) globalThis.__UNHEAD_ENTRIES__ = []
    globalThis.__UNHEAD_ENTRIES__.push(input)
  }
  return { patch() { }, dispose() { } }
}
export const useSeoMeta = () => ({ patch() { }, dispose() { } })
export const useHeadSafe = useHead
export const injectHead = () => ({ push() { return { patch() { }, dispose() { } } }, addEntry() { }, resolveTags: async () => [] })
export const createHead = () => ({
  push() { return { patch() { }, dispose() { } } },
  addEntry() { },
  resolveTags: async () => [],
  install() { },
})
export const headSymbol = Symbol.for('unhead')
export default { useHead, useSeoMeta, useHeadSafe, injectHead, createHead }
