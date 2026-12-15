import { useId, useLayoutEffect, useMemo, useRef, useState } from "react";
import { useTranslation } from "react-i18next";
import L from "leaflet";
import "leaflet/dist/leaflet.css";
import { labelPosition, nearLongitude, svgPoints, type Flight, type Pixel } from "../flightTracks";
import GridTools, { addGridScale } from "./GridTools";

type View = {
  size: L.Point;
  origin: L.Point;
  zoom: number;
  crs: L.CRS;
};

type Route = Flight & { coords: L.LatLng[] };

function routeGeometry(flights: Flight[], anchor: number) {
  const bounds = L.latLngBounds([]);
  let polar = false;
  const routes = flights.map((flight) => {
    const coords = flight.points.map(({ lat, lng }) => {
      if (Math.abs(lat) > 85) polar = true;
      const point = L.latLng(lat, nearLongitude(lng, anchor));
      bounds.extend(point);
      return point;
    });
    return { ...flight, coords };
  });
  return { routes, bounds, polar };
}

function fit(map: L.Map, bounds: L.LatLngBounds) {
  const size = map.getSize();
  if (size.x < 1 || size.y < 1) return;
  map.fitBounds(bounds, {
    paddingTopLeft: L.point(Math.min(64, size.x / 5), Math.min(50, size.y / 5)),
    paddingBottomRight: L.point(Math.min(88, size.x / 4), Math.min(62, size.y / 4)),
    maxZoom: 20, animate: false,
  });
}

// Draw each segment once. A thin, muted history and a bright leading edge
// keep the latest direction readable even when the flight completes a lap.
function Paths({ view, routes, select, hover }: {
  view: View;
  routes: Route[];
  select: (id: string) => void;
  hover: string | null;
}) {
  const { t } = useTranslation();
  const { size, origin, crs, zoom } = view;
  const labels: Pixel[] = [];
  const shapes = routes.map((route) => {
    const points = route.coords.map((position) => crs.latLngToPoint(position, zoom).subtract(origin));
    return { route, points, current: points[points.length - 1] };
  });
  const positions = shapes.map(({ current }) => current);
  // Keep a number at each actual position when the outer labels would
  // compete for space. The matching list always uses the same numbers.
  const compact = shapes.length > 6 || (shapes.length > 4 && size.y < 310);
  const highlight = routes.some(({ id }) => id === hover) ? hover : null;
  return (
    <svg className="flight-paths" width={size.x} height={size.y} aria-label={t("tracks.title")}>
      {shapes.map(({ route, points }) => {
        const start = points[0];
        const tail = Math.max(0, points.length - 26);
        const head = Math.max(0, points.length - 10);
        return (
          <g key={route.id} stroke={route.color} fill="none" strokeLinejoin="round" strokeLinecap="round"
            opacity={highlight && highlight !== route.id ? .22 : 1}>
            {tail > 0 && <polyline points={svgPoints(points.slice(0, tail + 1))} strokeWidth="1.5" opacity=".32" />}
            {head > 0 && <polyline points={svgPoints(points.slice(tail, head + 1))} strokeWidth="2" opacity=".65" />}
            <polyline className="flight-trail" points={svgPoints(points.slice(head))} strokeWidth="2.5" />
            <circle cx={start.x} cy={start.y} r="3.1" fill="#081526" strokeWidth="1.5" opacity=".85" />
            <polyline className="flight-hit" points={svgPoints(points)} stroke="transparent" strokeWidth={14}
              onClick={() => select(route.id)}><title>{route.label}</title></polyline>
          </g>
        );
      })}
      {shapes.map(({ route, current }) => {
        const label = compact ? null : labelPosition(current, labels, size.x, size.y, positions);
        if (label) labels.push(label);
        return (
          <Marker key={route.id} view={view} route={route} current={current} label={label} compact={compact}
            dimmed={!!highlight && highlight !== route.id} select={select} />
        );
      })}
    </svg>
  );
}

function Marker({ view, route, current, label, compact, dimmed, select }: {
  view: View;
  route: Route;
  current: Pixel;
  label: Pixel | null;
  compact: boolean;
  dimmed: boolean;
  select: (id: string) => void;
}) {
  const { t } = useTranslation();
  const aircraft = useRef<SVGGElement>(null);
  const sample = route.points[route.points.length - 1];
  const heading = route.manualHeading ?? sample.heading;
  const previous = useRef({ view, current, at: sample.at });
  const motion = useRef<{ animation: Animation; dx: number; dy: number } | null>(null);
  const { x, y } = current;
  useLayoutEffect(() => {
    const last = previous.current;
    previous.current = { view, current: { x, y }, at: sample.at };
    const active = motion.current;
    const progress = active?.animation.effect?.getComputedTiming().progress ?? 1;
    active?.animation.cancel();
    motion.current = null;
    const elapsed = sample.at - last.at;
    if (view !== last.view || elapsed <= 0 || elapsed > 1600 || !aircraft.current?.animate ||
        matchMedia("(prefers-reduced-motion: reduce)").matches) return;
    // If another sample arrives mid-animation, continue from the displayed
    // position. A pan or a change of scale always reprojects immediately.
    const dx = last.current.x - x + (active?.dx ?? 0) * (1 - progress);
    const dy = last.current.y - y + (active?.dy ?? 0) * (1 - progress);
    const animation = aircraft.current.animate([
      { transform: "translate(" + dx + "px," + dy + "px)" },
      { transform: "translate(0px,0px)" },
    ], { duration: Math.min(1000, elapsed), easing: "linear" });
    motion.current = { animation, dx, dy };
  }, [sample.at, view, x, y]);
  useLayoutEffect(() => () => motion.current?.animation.cancel(), []);

  const width = 14 + route.number.length * 7;
  return (
    <g fill={route.color} className="flight-marker" role="button" tabIndex={0} opacity={dimmed ? .45 : 1}
      aria-label={t("tracks.focus", { name: route.number + " " + route.label })} onClick={() => select(route.id)}
      onKeyDown={(e) => {
        if (e.key === "Enter" || e.key === " ") {
          e.preventDefault();
          select(route.id);
        }
      }}>
      <title>{route.label}</title>
      <g ref={aircraft}>
        {label && <line x1={x} y1={y} x2={label.x} y2={label.y} stroke={route.color} opacity=".62" />}
        <g transform={"translate(" + x + " " + y + ")"}>
          {compact ? (
            <>
              <circle r="12" fill="#091929" />
              <path d="M-4 -9 0 -15 4 -9Z" transform={"rotate(" + heading + ")"} />
              <circle r="10" />
              <text textAnchor="middle" y="3.7" fill="#081426"
                style={{ fontSize: route.number.length > 2 ? 8 : 10 }}>{route.number}</text>
            </>
          ) : (
            <>
              <circle r="18" opacity=".13" />
              <circle r="12.5" fill="#091929" stroke={route.color} strokeWidth="1.4" />
              <path d="M0 -8 6 6 0 3 -6 6Z" stroke={route.color} strokeWidth="1.2" strokeLinejoin="round"
                transform={"rotate(" + heading + ")"} />
            </>
          )}
        </g>
        {label && (
          <g transform={"translate(" + label.x + " " + label.y + ")"}>
            <rect x={-width / 2} y="-10" width={width} height="20" rx="6" stroke={route.color} fill="#0b1a2b" />
            <text textAnchor="middle" y="4">{route.number}</text>
          </g>
        )}
      </g>
    </g>
  );
}

export default function FlightMap({ flights, onSelect, seconds, hover }: {
  flights: Flight[];
  onSelect: (id: string) => void;
  seconds: number;
  hover: string | null;
}) {
  const { t } = useTranslation();
  const host = useRef<HTMLDivElement>(null);
  const map = useRef<L.Map | null>(null);
  const manual = useRef(false);
  const [view, setView] = useState<View | null>(null);
  const [resize, setResize] = useState(0);
  const lastResize = useRef(0);
  // Keep a stable copy of the world as older samples roll off a route that
  // crosses ±180°. A manually zoomed map must not jump by 360°.
  const [anchor] = useState(() => flights[0].points[0].lng);
  const { routes, bounds, polar } = useMemo(() => routeGeometry(flights, anchor), [flights, anchor]);
  const scope = routes.map((route) => route.id).join(",") + "/" + seconds;
  const grid = useId().replaceAll(":", "");

  useLayoutEffect(() => {
    const element = host.current!;
    const instance = L.map(element, {
      attributionControl: false, zoomControl: false, zoomAnimation: false, fadeAnimation: false,
      minZoom: 0, maxZoom: 23, zoomSnap: 0.25, zoomDelta: 1, scrollWheelZoom: "center",
      crs: polar ? L.CRS.EPSG4326 : L.CRS.EPSG3857,
    });
    map.current = instance;
    addGridScale(instance);
    const project = () => {
      const size = instance.getSize();
      const origin = instance.project(instance.getCenter()).subtract(size.divideBy(2));
      setView({ size, origin, crs: instance.options.crs!, zoom: instance.getZoom() });
    };
    const navigate = () => { manual.current = true; };
    instance.on("move resize", project);
    instance.on("dragstart", navigate);
    for (const event of ["wheel", "dblclick", "keydown", "touchstart"]) {
      element.addEventListener(event, navigate, { passive: true });
    }
    const observer = new ResizeObserver(() => {
      instance.invalidateSize({ animate: false });
      setResize((n) => n + 1);
    });
    observer.observe(element);
    return () => {
      observer.disconnect();
      for (const event of ["wheel", "dblclick", "keydown", "touchstart"]) {
        element.removeEventListener(event, navigate);
      }
      instance.remove();
      map.current = null;
    };
  }, [polar]);

  useLayoutEffect(() => {
    manual.current = false;
    fit(map.current!, bounds);
    // A new selection or time range resets the camera. New samples do not.
  }, [scope, polar]);

  useLayoutEffect(() => {
    const instance = map.current!;
    const resized = resize !== lastResize.current;
    lastResize.current = resize;
    if (manual.current) return;
    const size = instance.getSize();
    const visible = L.latLngBounds(instance.containerPointToLatLng([38, 32]),
      instance.containerPointToLatLng([size.x - 62, size.y - 45]));
    if (resized || !visible.contains(bounds)) fit(instance, bounds);
  }, [bounds, resize]);

  const zoom = (step: number) => {
    manual.current = true;
    map.current?.zoomIn(step, { animate: false });
  };
  return (
    <div className="flight-map">
      <div className="flight-base" ref={host} aria-label={t("tracks.navigation")} />
      {view && (
        <svg className="flight-grid" width="100%" height="100%" aria-hidden="true">
          <defs>
            <pattern id={grid} x={-view.origin.x % 64} y={-view.origin.y % 64} width="64" height="64" patternUnits="userSpaceOnUse">
              <path d="M0 32H64M32 0V64" fill="none" stroke="#1e3951" opacity=".4" />
              <path d="M0 64V0H64" fill="none" stroke="#294561" strokeWidth="1" opacity=".6" />
              <circle r="1.65" fill="#477397" opacity=".52" />
            </pattern>
          </defs>
          <rect width="100%" height="100%" fill={"url(#" + grid + ")"} />
        </svg>
      )}
      {view && <Paths view={view} routes={routes} select={onSelect} hover={hover} />}
      <div className="flight-north" aria-hidden="true">N<svg viewBox="0 0 20 20"><path fill="currentColor" d="M10 1 18 19 10 15 2 19Z" /></svg></div>
      <GridTools zoom={zoom} resetLabel={t("tracks.fit")} reset={() => {
        manual.current = false;
        fit(map.current!, bounds);
      }} />
    </div>
  );
}
