import { createPinia } from "pinia";
import { flushPromises, mount } from "@vue/test-utils";
import { NMessageProvider, NPagination, NPopconfirm } from "naive-ui";
import { defineComponent, h } from "vue";
import { beforeEach, describe, expect, it, vi } from "vitest";

import { i18n } from "@/i18n";
import SystemSessionsPage from "@/pages/SystemSessionsPage.vue";

const apiMocks = vi.hoisted(() => ({
  changePassword: vi.fn(),
  listSessions: vi.fn(),
  revokeSession: vi.fn(),
  revokeOthers: vi.fn(),
}));

vi.mock("@/services/api/mfa", () => ({
  mfaApi: { status: vi.fn().mockResolvedValue({ enabled: false, recoveryRemaining: 0, recentRecovery: false }) },
}));

vi.mock("@/services/api/auth", () => ({
  authApi: {
    changePassword: apiMocks.changePassword,
    listSessions: apiMocks.listSessions,
    revokeSession: apiMocks.revokeSession,
    revokeOthers: apiMocks.revokeOthers,
  },
}));

describe("SystemSessionsPage", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("shows session source context", async () => {
    apiMocks.listSessions.mockResolvedValue([
      {
        id: "os_1",
        current: true,
        remoteAddr: "203.0.113.24",
        remoteAddrChanged: true,
        userAgent: "tictick-hi-test/1.0",
        userAgentChanged: true,
        createdAt: "2026-01-01T00:00:00Z",
        expiresAt: "2026-01-02T00:00:00Z",
      },
    ]);
    const Host = defineComponent({
      render: () => h(NMessageProvider, null, { default: () => h(SystemSessionsPage) }),
    });

    const wrapper = mount(Host, {
      global: {
        plugins: [i18n, createPinia()],
      },
    });
    await flushPromises();

    expect(wrapper.text()).toContain("来源地址");
    expect(wrapper.text()).toContain("203.0.113.24");
    expect(wrapper.text()).toContain("User-Agent");
    expect(wrapper.text()).toContain("tictick-hi-test/1.0");
    expect(wrapper.text()).toContain("已变化");
    expect(wrapper.get(".session-user-agent").attributes("title")).toBe("tictick-hi-test/1.0");
  });

  it("revokes other browsers only after confirmation and refreshes the list", async () => {
    const current = { id: "current", current: true };
    apiMocks.listSessions.mockResolvedValueOnce([current, { id: "other", current: false }]).mockResolvedValueOnce([current]);
    apiMocks.revokeOthers.mockResolvedValue({ revokedSessionCount: 1 });
    const page = mount(defineComponent({
      render: () => h(NMessageProvider, null, { default: () => h(SystemSessionsPage) }),
    }), { global: { plugins: [i18n, createPinia()] } });
    try {
      await flushPromises();
      expect(apiMocks.revokeOthers).not.toHaveBeenCalled();
      page.getComponent(NPopconfirm).vm.$emit("positive-click");
      await flushPromises();
      expect(apiMocks.revokeOthers).toHaveBeenCalledOnce();
      expect(page.get(".revoke-others").attributes("disabled")).toBeDefined();
      expect(page.findAll(".sessions-table tbody tr")).toHaveLength(1);
    } finally {
      page.unmount();
    }
  });

  it("submits password changes and refreshes sessions", async () => {
    apiMocks.listSessions.mockResolvedValue([
      {
        id: "os_1",
        current: true,
        createdAt: "2026-01-01T00:00:00Z",
        expiresAt: "2026-01-02T00:00:00Z",
      },
    ]);
    apiMocks.changePassword.mockResolvedValue({ status: "ok", revokedSessionCount: 1 });
    const Host = defineComponent({
      render: () => h(NMessageProvider, null, { default: () => h(SystemSessionsPage) }),
    });

    const wrapper = mount(Host, {
      global: {
        plugins: [i18n, createPinia()],
        stubs: { teleport: true },
      },
    });
    await flushPromises();

    expect(wrapper.find(".password-form").exists()).toBe(false);
    await wrapper.get(".open-password-dialog").trigger("click");
    await flushPromises();

    const inputs = wrapper.findAll(".password-form input");
    await inputs[0].setValue("secret123A");
    await inputs[1].setValue("secret456B");
    await inputs[2].setValue("secret456B");
    await wrapper.get(".password-form").trigger("submit");
    await flushPromises();

    expect(apiMocks.changePassword).toHaveBeenCalledWith({
      currentPassword: "secret123A",
      newPassword: "secret456B",
    });
    expect(apiMocks.listSessions).toHaveBeenCalledTimes(2);
    wrapper.unmount();
  });

  it("keeps the current session first and returns to the previous page after revoking its last row", async () => {
    const sessions = Array.from({ length: 11 }, (_, index) => ({
      id: `session_${index}`,
      current: index === 10,
      createdAt: "2026-01-01T00:00:00Z",
      expiresAt: "2026-01-02T00:00:00Z",
    }));
    apiMocks.listSessions
      .mockResolvedValueOnce(sessions)
      .mockResolvedValueOnce(sessions.filter((session) => session.id !== "session_9"));
    apiMocks.revokeSession.mockResolvedValue(undefined);
    const wrapper = mount(defineComponent({
      render: () => h(NMessageProvider, null, { default: () => h(SystemSessionsPage) }),
    }), { global: { plugins: [i18n, createPinia()] } });

    try {
      await flushPromises();
      expect(wrapper.findAll("tbody tr")).toHaveLength(10);
      expect(wrapper.get("tbody tr .session-id").text()).toBe("session_10");

      wrapper.getComponent(NPagination).vm.$emit("update:page", 2);
      await flushPromises();
      expect(wrapper.findAll("tbody tr")).toHaveLength(1);
      expect(wrapper.get("tbody tr .session-id").text()).toBe("session_9");

      await wrapper.get("tbody button").trigger("click");
      await flushPromises();
      expect(apiMocks.revokeSession).toHaveBeenCalledWith("session_9");
      expect(wrapper.findAll("tbody tr")).toHaveLength(10);
      expect(wrapper.findComponent(NPagination).exists()).toBe(false);
    } finally {
      wrapper.unmount();
    }
  });
});
