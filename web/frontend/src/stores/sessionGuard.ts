// Only deliberate input extends the idle deadline. Polls, timers and focus changes never do.
import { watch } from "vue";
import type { Router } from "vue-router";
import { authApi } from "@/services/api/auth";
import { apiClient } from "@/services/api/client";
import { useAuthStore } from "@/stores/auth";

const inputEvents = ["pointerdown", "keydown", "wheel", "touchstart"] as const;

export function installSessionGuard(router: Router) {
  const auth = useAuthStore();
  let timer: number | undefined;
  let lastActivity = 0;
  let checking = false;

  function expire() {
    if (!auth.operator) return;
    auth.operator = null;
    const route = router.currentRoute.value;
    if (!route.meta.public) void router.replace({ name: "login", query: { redirect: route.fullPath } });
  }

  function deadline() {
    return Date.parse(auth.operator?.sessionExpiresAt ?? "");
  }

  // Another tab may have extended this session. Check the server without renewing it.
  async function sync(active: boolean) {
    const operator = auth.operator;
    if (!operator || checking) return;
    checking = true;
    try {
      const next = await (active ? authApi.activity() : authApi.me());
      if (operator !== auth.operator) return;
      if (next.id !== operator.id || Date.parse(next.sessionExpiresAt ?? "") <= Date.now()) {
        expire();
        return;
      }
      operator.sessionExpiresAt = next.sessionExpiresAt;
    } catch {
      if (operator === auth.operator) {
        lastActivity = 0;
        if (deadline() <= Date.now()) expire();
      }
    } finally {
      checking = false;
    }
  }

  function onInput(event: Event) {
    if (!event.isTrusted || document.hidden || !auth.operator || checking) return;
    const now = Date.now();
    if (now >= deadline()) {
      void sync(false);
    } else if (now - lastActivity >= 15_000) {
      lastActivity = now;
      void sync(true);
    }
  }

  function onVisibility() {
    if (!document.hidden && auth.operator) void sync(false);
  }

  const stop = watch(() => auth.operator?.sessionExpiresAt, () => {
    window.clearTimeout(timer);
    if (Number.isFinite(deadline())) {
      timer = window.setTimeout(() => void sync(false), Math.max(0, deadline() - Date.now()));
    } else {
      lastActivity = 0;
    }
  }, { immediate: true });
  apiClient.onSessionExpired = expire;
  for (const name of inputEvents) window.addEventListener(name, onInput, { capture: true, passive: true });
  document.addEventListener("visibilitychange", onVisibility);
  return () => {
    stop();
    window.clearTimeout(timer);
    apiClient.onSessionExpired = undefined;
    for (const name of inputEvents) window.removeEventListener(name, onInput, true);
    document.removeEventListener("visibilitychange", onVisibility);
  };
}
