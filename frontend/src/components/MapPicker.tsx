import { Button } from "antd";
import { useLayoutEffect, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import { altitudeValue, coordinateValue, validGPSFix } from "../coordinates";
import type { config } from "../models";
import { nearLongitude } from "../flightTracks";
import { ClearableTextInput } from "./ClearableInput";
import { Field } from "./ConfigFields";
import GridTools, { addGridScale } from "./GridTools";
import Modal from "./Modal";

interface Props {
  position: config.GPS;
  altitude: number;
  gpsEnabled: boolean;
  precisionDFEnabled: boolean;
  readOnly: boolean;
  onConfirm: (position: config.GPS, altitude: number) => void;
  onClose: () => void;
}

// The grid and its labels move together. The local projection covers both poles.
function gridLabels(view: L.Map) {
  const size = view.getSize();
  const origin = view.latLngToContainerPoint([0, 0]);
  const x = origin.x % 128;
  const y = origin.y % 64;
  const precision = Math.max(1, Math.ceil(view.getZoom() * Math.log10(2)) - 1);
  const columns = [];
  const rows = [];
  for (let left = x; left < size.x - 96; left += 128) {
    if (left < 70) continue;
    const lng = view.containerPointToLatLng([left, 0]).wrap().lng;
    columns.push({ left, label: lng.toFixed(precision) });
  }
  for (let top = y; top < size.y - 36; top += 64) {
    if (top < 30) continue;
    const lat = view.containerPointToLatLng([0, top]).lat;
    if (Math.abs(lat) <= 90) rows.push({ top, label: lat.toFixed(precision) });
  }
  return { x, y, columns, rows };
}

export default function MapPicker({ position, altitude, gpsEnabled, precisionDFEnabled, readOnly, onConfirm, onClose }: Props) {
  const { t } = useTranslation();
  const container = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const marker = useRef<L.Marker | null>(null);
  const [draft, setDraft] = useState({ lat: String(position.lat), lng: String(position.lng) });
  const [height, setHeight] = useState(String(altitude));
  const latitude = coordinateValue(draft.lat, 90);
  const longitude = coordinateValue(draft.lng, 180);
  const metres = altitudeValue(height, precisionDFEnabled);
  const invalidFix = gpsEnabled && latitude !== null && longitude !== null && !validGPSFix(latitude, longitude);
  const errorKey = latitude === null || longitude === null ? "map.invalid"
    : metres === null ? "map.invalidAltitude" : invalidFix ? "gps.badPosition" : null;
  const [grid, setGrid] = useState<ReturnType<typeof gridLabels>>();

  useLayoutEffect(() => {
    const start = { lat: latitude ?? 0, lng: longitude ?? 0 };
    const view = L.map(container.current!, {
      crs: L.CRS.EPSG4326, attributionControl: false, zoomControl: false,
      zoomAnimation: false, markerZoomAnimation: false, minZoom: 2, maxZoom: 21,
    }).setView(start, 13);
    map.current = view;
    addGridScale(view);
    const pin = L.marker(start, {
      draggable: !readOnly, keyboard: false,
      icon: L.divIcon({ className: "map-point", iconSize: [20, 20] }),
    }).addTo(view);
    marker.current = pin;
    const select = (point: L.LatLng) => {
      const bounded = Math.max(-90, Math.min(90, point.lat));
      pin.setLatLng([bounded, point.lng]);
      setDraft({ lat: bounded.toFixed(7), lng: point.wrap().lng.toFixed(7) });
    };
    if (!readOnly) {
      pin.on("dragend", () => select(pin.getLatLng()));
      view.on("click", (event: L.LeafletMouseEvent) => select(event.latlng));
    }
    view.on("moveend", () => {
      const center = view.getCenter();
      const point = pin.getLatLng();
      pin.setLatLng([point.lat, nearLongitude(point.lng, center.lng)]);
      if (Math.abs(center.lat) > 90) view.panTo([Math.sign(center.lat) * 90, center.lng], { animate: false });
    });
    const redraw = () => setGrid(gridLabels(view));
    view.on("move resize", redraw);
    const observer = new ResizeObserver(() => view.invalidateSize({ animate: false }));
    observer.observe(container.current!);
    redraw();
    return () => {
      observer.disconnect();
      view.remove();
      marker.current = null;
      map.current = null;
    };
  }, [readOnly]);

  const move = (next: typeof draft) => {
    setDraft(next);
    const lat = coordinateValue(next.lat, 90);
    const lng = coordinateValue(next.lng, 180);
    if (lat !== null && lng !== null) {
      marker.current?.setLatLng([lat, lng]);
      map.current?.setView([lat, lng], map.current.getZoom(), { animate: false });
    }
  };

  return (
    <Modal title={t("gps.position")} onClose={onClose} wide>
      <form onSubmit={(event) => {
        event.preventDefault();
        if (!readOnly && !invalidFix && latitude !== null && longitude !== null && metres !== null) {
          onConfirm({ lat: latitude, lng: longitude }, metres);
        }
      }}>
        <div className="map-body" data-readonly={readOnly || undefined}>
          <div className="map-canvas" ref={container} aria-label={t("config.map")} />
          {grid && (
            <div className="map-grid" aria-hidden="true" style={{ backgroundPosition: grid.x + "px " + grid.y + "px" }}>
              {grid.columns.map(({ left, label }) => <span className="map-longitude" key={left} style={{ left }}>{label}°</span>)}
              {grid.rows.map(({ top, label }) => <span className="map-latitude" key={top} style={{ top }}>{label}°</span>)}
            </div>
          )}
          <GridTools zoom={(step) => map.current?.zoomIn(step, { animate: false })}
            resetLabel={t("map.center")} reset={() => {
              const point = marker.current?.getLatLng();
              if (point) map.current?.panTo(point, { animate: false });
            }} />
        </div>
        <p className="map-hint">{t("gps.shared")}</p>
        <p className="map-hint" role={errorKey ? "alert" : undefined}>
          {t(errorKey ?? (readOnly ? "workspace.readOnly" : "map.hint"))}
        </p>
        <div className="form-grid map-coordinates">
          {(["lat", "lng"] as const).map((field) => {
            const label = t("config." + field);
            const error = invalidFix || (field === "lat" ? latitude : longitude) === null;
            return (
              <Field key={field} label={label}>
                <ClearableTextInput aria-label={label} value={draft[field]} inputMode="decimal"
                  readOnly={readOnly} autoFocus={!readOnly && field === "lat"}
                  aria-invalid={error} status={error ? "error" : undefined}
                  onValueChange={(value) => move({ ...draft, [field]: value })} />
              </Field>
            );
          })}
          <Field label={t("gps.altitude")}>
            <ClearableTextInput aria-label={t("gps.altitude")} value={height} inputMode="decimal" readOnly={readOnly}
              aria-invalid={metres === null} status={metres === null ? "error" : undefined} onValueChange={setHeight} />
          </Field>
        </div>
        <footer className="dialog-actions">
          <Button onClick={onClose}>{t(readOnly ? "app.close" : "app.cancel")}</Button>
          {!readOnly && <Button type="primary" htmlType="submit" disabled={!!errorKey}>{t("app.confirm")}</Button>}
        </footer>
      </form>
    </Modal>
  );
}
