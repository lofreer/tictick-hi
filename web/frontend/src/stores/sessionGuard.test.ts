// Ensure that passive browser events can never keep a login alive.
import { createPinia, setActivePinia } from "pinia";
import { nextTick } from "vue";
import type { Router } from "vue-router";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { authApi } from "@/services/api/auth";
import { useAuthStore } from "@/stores/auth";
import { installSessionGuard } from "./sessionGuard";

const replace = vi.fn();
const router = { replace, currentRoute: { value: { meta: {}, fullPath: "/system/sessions" } } } as unknown as Router;
const signedIn = (after: number) => ({
  id: "user", username: "test", enabled: true, role: "operator",
  createdAt: "", updatedAt: "", sessionExpiresAt: new Date(Date.now() + after).toISOString(),
});

describe("session guard", () => {
  let stop: () => void;
  beforeEach(() => {
    vi.useFakeTimers();
    setActivePinia(createPinia());
    useAuthStore().operator = signedIn(1000);
    replace.mockReset();
    vi.spyOn(authApi, "activity").mockResolvedValue(signedIn(3000));
    stop = installSessionGuard(router);
  });
  afterEach(() => {
    stop();
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("locks the page on expiry and never renews for simulated input", async () => {
    vi.spyOn(authApi, "me").mockRejectedValue(new Error("expired"));
    window.dispatchEvent(new Event("keydown"));
    await vi.advanceTimersByTimeAsync(1000);
    expect(authApi.activity).not.toHaveBeenCalled();
    expect(useAuthStore().operator).toBeNull();
    expect(replace).toHaveBeenCalledWith({ name: "login", query: { redirect: "/system/sessions" } });
  });

  it("accepts an extension from another tab without posting activity", async () => {
    vi.spyOn(authApi, "me").mockResolvedValueOnce(signedIn(3000)).mockRejectedValueOnce(new Error("expired"));
    await vi.advanceTimersByTimeAsync(1000);
    await nextTick();
    expect(useAuthStore().operator?.id).toBe("user");
    await vi.advanceTimersByTimeAsync(2000);
    expect(authApi.activity).not.toHaveBeenCalled();
    expect(useAuthStore().operator).toBeNull();
  });
});
