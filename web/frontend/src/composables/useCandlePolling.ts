import { onMounted, onUnmounted } from "vue";

export function useCandlePolling(refresh: () => Promise<void>) {
  let pending = false;
  let timer: ReturnType<typeof setInterval> | undefined;
  onMounted(() => {
    timer = setInterval(async () => {
      if (pending || document.hidden) return;
      pending = true;
      try {
        await refresh();
      } finally {
        pending = false;
      }
    }, 10_000);
  });
  onUnmounted(() => clearInterval(timer));
}
