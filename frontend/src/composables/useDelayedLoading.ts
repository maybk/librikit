import { onScopeDispose, ref, toValue, watch, type MaybeRefOrGetter, type Ref } from 'vue'

const DEFAULT_LOADING_DELAY_MS = 150

/**
 * 延迟暴露加载态：本地毫秒级读取内不闪现加载指示器，仅当请求持续超过阈值后才显示，
 * 并在请求结束或作用域销毁时立即取消计时器。
 */
export function useDelayedLoading(
  loading: MaybeRefOrGetter<boolean>,
  delayMs = DEFAULT_LOADING_DELAY_MS,
): Readonly<Ref<boolean>> {
  const visible = ref(false)
  let timer: ReturnType<typeof setTimeout> | null = null

  const clearTimer = () => {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  watch(
    () => toValue(loading),
    (active) => {
      clearTimer()
      if (!active) {
        visible.value = false
        return
      }
      if (delayMs <= 0) {
        visible.value = true
        return
      }
      timer = setTimeout(() => {
        timer = null
        visible.value = true
      }, delayMs)
    },
    { immediate: true },
  )

  onScopeDispose(clearTimer)
  return visible
}
