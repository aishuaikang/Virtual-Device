import aircraft from "../assets/quadcopter.webp";

// This is the launch screen. Only live sessions show sampled flight paths.
export default function FlightIllustration() {
  return (
    <div className="flight-art" aria-hidden="true">
      <div className="orbital-light" />
      <svg className="flight-orbits" viewBox="0 0 680 380" fill="none">
        <defs>
          <linearGradient id="ring" x1="0" x2="1">
            <stop stopColor="currentColor" stopOpacity=".15" />
            <stop offset=".3" stopColor="currentColor" />
            <stop offset=".65" stopColor="currentColor" stopOpacity=".7" />
            <stop offset="1" stopColor="currentColor" stopOpacity=".15" />
          </linearGradient>
          <radialGradient id="light">
            <stop stopColor="currentColor" stopOpacity=".38" /><stop offset="1" stopColor="currentColor" stopOpacity="0" />
          </radialGradient>
        </defs>
        <g transform="translate(340,281) scale(1,.254)">
          <circle r="234" fill="url(#light)" />
          <g stroke="url(#ring)" strokeWidth="1.7">
            <circle r="236" opacity=".27" /><circle r="190" opacity=".6" />
            <circle r="149" opacity=".38" /><circle r="82" opacity=".45" />
          </g>
          <g className="orbit-marks" stroke="currentColor">
            <circle r="221" strokeDasharray="1.5 8.2" strokeWidth="7" opacity=".42"/>
            <circle r="190" strokeDasharray="180 300 70 200 35 409" strokeWidth="5" />
            <circle r="149" strokeDasharray="86 150 9 36 195 460" strokeWidth="4" />
          </g>
          <circle className="orbit-wave" stroke="currentColor" strokeWidth="2" r="130" />
        </g>
        <g opacity=".6" stroke="currentColor" strokeWidth="1.8">
          <path d="M88 165h9m-4.5-4.5v9M545 46h10m-5-5v10M570 250h8m-4-4v8M190 262h7m-3.5-3.5v7" />
        </g>
      </svg>
      <img src={aircraft} alt="" draggable={false} width="1400" height="725" />
    </div>
  );
}
