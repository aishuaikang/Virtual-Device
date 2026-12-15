// Keep the input text separate from the last plotted point. Empty or invalid
// input must never submit the point that was valid before the edit.
export function coordinateValue(text: string, limit: 90 | 180): number | null {
  const decimal = text.trim().replace(",", ".").replace("−", "-");
  if (!/^[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?$/i.test(decimal)) return null;
  const value = Number(decimal);
  return Math.abs(value) <= limit ? value : null;
}
