import { nextTick, onScopeDispose, watch, type WatchSource } from 'vue'
import { useRoute } from 'vue-router'

const SETTLE_MS = 3000
// Compartilhado: página e painel observam o mesmo endereço, e só um deles deve levar até o destino.
let done = ''

/**
 * Leva ao elemento do endereço (#id) quando ele já existe na tela. Os painéis acima dele carregam depois e empurram o
 * conteúdo, então o alinhamento é refeito por alguns segundos; qualquer gesto da pessoa encerra na hora.
 */
export function useHashTarget(ready: WatchSource<unknown>) {
  const route = useRoute()
  let stop = () => {}

  function go(el: HTMLElement) {
    stop()
    const align = () => el.scrollIntoView({ block: 'start' })
    if (!el.hasAttribute('tabindex')) el.tabIndex = -1
    align()
    el.focus({ preventScroll: true })
    const observer = typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(align)
    observer?.observe(document.body)
    const gestures = ['wheel', 'touchstart', 'pointerdown', 'keydown'] as const
    const timer = setTimeout(() => stop(), SETTLE_MS)
    stop = () => {
      observer?.disconnect()
      clearTimeout(timer)
      for (const g of gestures) removeEventListener(g, stop)
      stop = () => {}
    }
    for (const g of gestures) addEventListener(g, stop, { passive: true })
  }

  async function find() {
    // Uma vez por endereço: a lista recarrega sozinha e não pode puxar a tela de volta.
    if (!route.hash || done === route.fullPath) return
    await nextTick()
    const el = document.getElementById(route.hash.slice(1))
    if (!el) return
    done = route.fullPath
    go(el)
  }
  watch(ready, find, { immediate: true, flush: 'post' })
  watch(
    () => route.fullPath,
    () => {
      done = ''
      void find()
    },
  )
  onScopeDispose(() => {
    stop()
    done = ''
  })
  return { go: (id: string) => {
    const el = document.getElementById(id)
    if (el) go(el)
  } }
}
