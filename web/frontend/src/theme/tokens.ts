import type { GlobalThemeOverrides } from "naive-ui";

import type { ThemeMode } from "@/types/app";

export const appColors = {
  gold: "#f0b90b",
  goldDark: "#c99400",
  success: "#0ecb81",
  danger: "#f6465d",
  warning: "#f0a32a",
  info: "#3099e6",
};

export const chartAxisFontSize = 13;
export const chartMobileAxisFontSize = 13;
export const chartRightPriceScaleWidth = {
  desktop: 56,
  narrowDesktop: 56,
  mobile: 54,
};

const baseThemeOverrides: GlobalThemeOverrides = {
  common: {
    primaryColor: appColors.gold,
    primaryColorHover: "#f5c525",
    primaryColorPressed: appColors.goldDark,
    primaryColorSuppl: "#f8d33a",
    successColor: appColors.success,
    warningColor: appColors.warning,
    errorColor: appColors.danger,
    infoColor: appColors.info,
    borderRadius: "6px",
    borderRadiusSmall: "4px",
    fontSizeSmall: "12px",
    fontSizeMedium: "13px",
    fontSizeLarge: "14px",
    fontFamily:
      "Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, Segoe UI, sans-serif",
  },
  Button: {
    borderRadiusSmall: "4px",
    borderRadiusMedium: "6px",
    borderRadiusLarge: "8px",
    fontWeightStrong: "600",
    heightSmall: "28px",
    heightMedium: "32px",
    heightLarge: "36px",
  },
  Card: {
    borderRadius: "10px",
    paddingMedium: "20px",
    borderColor: "var(--tt-line)",
  },
  DataTable: {
    thFontWeight: "600",
    thFontSizeSmall: "11px",
  },
  Tag: {
    borderRadius: "4px",
    fontSizeSmall: "11px",
    fontSizeMedium: "12px",
  },
  Input: {
    borderRadius: "6px",
    heightMedium: "34px",
    heightLarge: "38px",
  },
  Select: {
    peers: {
      InternalSelection: {
        heightMedium: "34px",
      },
    },
  },
  Modal: {
    borderRadius: "10px",
  },
};

export function themeOverrides(mode: ThemeMode): GlobalThemeOverrides {
  const dark = mode === "dark";
  const surface = dark ? "#1e2329" : "#ffffff";
  const subtle = dark ? "#13161a" : "#f0f1f3";
  const line = dark ? "#2b3139" : "#e6e8ec";
  const tableHover = dark ? "#2b2620" : "#fef6d8";

  return {
    ...baseThemeOverrides,
    common: {
      ...baseThemeOverrides.common,
      bodyColor: surface,
      baseColor: surface,
      cardColor: surface,
      modalColor: surface,
      popoverColor: dark ? "#2b3139" : "#ffffff",
      borderColor: line,
      dividerColor: dark ? "#1e2329" : "#f0f1f3",
      inputColor: dark ? "#252a31" : "#fafbfc",
      tableColor: surface,
      tableColorHover: tableHover,
      tableHeaderColor: subtle,
      actionColor: dark ? "#5e6673" : "#929aa5",
      placeholderColor: dark ? "#3e4652" : "#c4c8cf",
    },
    DataTable: {
      ...baseThemeOverrides.DataTable,
      thColor: subtle,
      tdColorHover: tableHover,
    },
  };
}

export function applyThemeAttribute(mode: ThemeMode) {
  document.documentElement.dataset.theme = mode;
  document.documentElement.style.colorScheme = mode;
}

export function chartTheme(mode: ThemeMode) {
  const dark = mode === "dark";

  return {
    layout: {
      background: { color: dark ? "#0b0e11" : "#ffffff" },
      fontFamily:
        "Inter, ui-sans-serif, system-ui, -apple-system, BlinkMacSystemFont, Segoe UI, sans-serif",
      fontSize: chartAxisFontSize,
      textColor: dark ? "#5e6673" : "#76808f",
    },
    grid: {
      vertLines: { color: dark ? "#1e2329" : "#f0f1f3" },
      horzLines: { color: dark ? "#1e2329" : "#f0f1f3" },
    },
    rightPriceScale: {
      borderColor: dark ? "#2b3139" : "#e6e8ec",
      minimumWidth: chartRightPriceScaleWidth.desktop,
    },
    timeScale: {
      borderColor: dark ? "#2b3139" : "#e6e8ec",
      timeVisible: true,
    },
    crosshair: {
      vertLine: { color: "#3099e6" },
      horzLine: { color: "#3099e6" },
    },
  };
}
