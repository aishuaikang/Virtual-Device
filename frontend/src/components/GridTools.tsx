import { useTranslation } from "react-i18next";
import L from "leaflet";
import Icon from "./Icon";

export function addGridScale(view: L.Map) {
  const maxWidth = 90;
  const scale = L.control.scale({ imperial: false, maxWidth }).addTo(view);
  const update = () => {
    const y = view.getSize().y / 2;
    const meters = view.distance(view.containerPointToLatLng([0, y]), view.containerPointToLatLng([maxWidth, y]));
    // At the poles even the entire viewport may represent less than a metre
    // horizontally. Leaflet's smallest label is 1 m, which would overflow.
    scale.getContainer()!.hidden = meters < 1 || !Number.isFinite(meters);
  };
  view.whenReady(update);
  view.on("move resize", update);
}

export default function GridTools({ zoom, reset, resetLabel }: {
  zoom: (step: number) => void;
  reset: () => void;
  resetLabel: string;
}) {
  const { t } = useTranslation();
  return (
    <div className="flight-tools">
      <button type="button" aria-label={t("map.zoomIn")} title={t("map.zoomIn")} onClick={() => zoom(1)}>
        <Icon name="plus" />
      </button>
      <button type="button" aria-label={t("map.zoomOut")} title={t("map.zoomOut")} onClick={() => zoom(-1)}>
        <Icon name="minus" />
      </button>
      <button type="button" aria-label={resetLabel} title={resetLabel} onClick={reset}>
        <Icon name="fit" />
      </button>
    </div>
  );
}
