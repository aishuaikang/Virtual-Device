import { useTranslation } from "react-i18next";
import CopyAddress from "./CopyAddress";
import Icon from "./Icon";

export default function FPVAddress({ url, compact = false }: { url: string; compact?: boolean }) {
  const { t } = useTranslation();
  return (
    <CopyAddress value={url} hint={t("fpv.copy", { url })} className={compact ? "fpv-address compact" : "fpv-address"}>
      {compact && <><Icon name="video" width={16} height={16} />FPV<span className="rtsp-label">RTSP</span></>}
    </CopyAddress>
  );
}
