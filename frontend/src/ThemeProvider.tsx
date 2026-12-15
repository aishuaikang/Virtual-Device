import { ConfigProvider, theme } from "antd";
import zh from "antd/locale/zh_CN";
import en from "antd/locale/en_US";
import tr from "antd/locale/tr_TR";
import fr from "antd/locale/fr_FR";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { getCurrentLanguage } from "./i18n";

const locales = { zh, en, tr, fr };

export default function ThemeProvider({ children }: { children: ReactNode }) {
  useTranslation();
  return (
    <ConfigProvider componentSize="middle" locale={locales[getCurrentLanguage()]} theme={{
      algorithm: theme.darkAlgorithm,
      token: {
        colorPrimary: "#338aff", colorInfo: "#59adff",
        colorText: "#e3efff", colorTextSecondary: "#9aaeca", colorTextDisabled: "#8297b4",
        colorBorder: "#314761", colorBorderSecondary: "#213751", colorBgLayout: "#080f1e",
        colorBgContainer: "#101c30", colorBgElevated: "#15253d",
        colorFillSecondary: "#23344d", colorBgContainerDisabled: "#0e1828",
        colorError: "#fb7185", colorErrorHover: "#ff99a8",
        borderRadius: 7, fontSize: 14, controlHeight: 36, controlHeightSM: 28,
        fontFamily: '"Avenir Next", "Segoe UI Variable Text", "PingFang SC", "Microsoft YaHei", sans-serif',
      },
      components: {
        Button: { primaryShadow: "0 2px 3px #275ee721", defaultShadow: "none", fontWeight: 500 },
        InputNumber: { controlWidth: 120 },
      },
    }}>
      {children}
    </ConfigProvider>
  );
}
