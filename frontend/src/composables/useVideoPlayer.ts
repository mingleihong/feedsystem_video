import { onBeforeUnmount, ref, watch, type Ref } from 'vue'

export function useVideoPlayer(scroller: Ref<HTMLDivElement | null>, itemCount: Ref<number>) {
  const activeIndex = ref(0)
  let slideHeight = 0
  let scrollFrame = 0

  function scrollToIndex(index: number, behavior: ScrollBehavior = 'smooth') {
    const target = Math.max(0, Math.min(index, itemCount.value - 1))
    const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches
    scroller.value?.scrollTo({ top: target * slideHeight, behavior: reducedMotion ? 'auto' : behavior })
  }

  function onScroll() {
    if (scrollFrame) return
    scrollFrame = window.requestAnimationFrame(() => {
      scrollFrame = 0
      if (!scroller.value || !slideHeight) return
      const index = Math.round(scroller.value.scrollTop / slideHeight)
      activeIndex.value = Math.max(0, Math.min(index, itemCount.value - 1))
    })
  }

  function resetPosition() {
    window.cancelAnimationFrame(scrollFrame)
    scrollFrame = 0
    activeIndex.value = 0
    scrollToIndex(0, 'auto')
  }

  watch(scroller, (el, _, onCleanup) => {
    if (!el) return
    slideHeight = el.getBoundingClientRect().height
    const observer = new ResizeObserver(([entry]) => {
      if (!entry || slideHeight === entry.contentRect.height) return
      slideHeight = entry.contentRect.height
      scrollToIndex(activeIndex.value, 'auto')
    })
    observer.observe(el)
    onCleanup(() => observer.disconnect())
  }, { flush: 'post' })

  onBeforeUnmount(() => window.cancelAnimationFrame(scrollFrame))

  return { activeIndex, scrollToIndex, onScroll, resetPosition }
}
