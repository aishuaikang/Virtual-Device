// Keep the input text separate from the last plotted point. Empty or invalid
// input must never submit the point that was valid before the edit.
export function decimalValue(text: string): number | null {
  const decimal = text.trim().replace(",", ".").replace("−", "-");
  if (!/^[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?$/i.test(decimal)) return null;
  const value = Number(decimal);
  return Number.isFinite(value) ? value : null;
}

export function coordinateValue(text: string, limit: 90 | 180): number | null {
  const value = decimalValue(text);
  return value !== null && Math.abs(value) <= limit ? value : null;
}

export function altitudeValue(text: string, precisionDFEnabled: boolean): number | null {
  const metres = decimalValue(text);
  // Precision DF reports the station altitude as an IEEE 754 binary32 value.
  if (precisionDFEnabled && metres !== null && Math.abs(metres) > 3.4028234663852886e38) return null;
  return metres;
}

// Match the GPS platform's checks at the precision of the transmitted fix.
export function validGPSFix(lat: number, lng: number) {
  const y = Math.round(Math.abs(lat) * 60 * 1e6);
  const x = Math.round(Math.abs(lng) * 60 * 1e6);
  return y !== 0 && x !== 0 && (y >= 6e6 || x >= 6e6);
}
