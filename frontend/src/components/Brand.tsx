import { useTranslation } from "react-i18next";
import mark from "../assets/brand.svg";

export default function Brand() {
  const { t } = useTranslation();
  return (
    <div className="app-brand">
      <img src={mark} alt="" width="36" height="36" draggable={false} />
      <strong>{t("app.title")}</strong>
    </div>
  );
}
