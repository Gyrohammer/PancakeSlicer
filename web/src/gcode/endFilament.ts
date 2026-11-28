const ANCHOR = '; pull back filament to AMS';
const WINDOW = 60;
const M621 = /^\s*;?\s*M621\b/;

export interface EndUnloadRegion {
  start: number;
  end: number;
}

export function endUnloadRegion(gcode: string): EndUnloadRegion | null {
  const lines = gcode.split('\n');
  const start = lines.findIndex((line) => line.includes(ANCHOR));
  if (start < 0) return null;
  let end = -1;
  for (let i = start + 1; i < lines.length && i <= start + WINDOW; i++) if (M621.test(lines[i])) end = i;
  return end < 0 ? null : { start, end };
}

const body = (gcode: string, region: EndUnloadRegion) => gcode.split('\n').slice(region.start + 1, region.end + 1);

export function endUnloadDisabled(gcode: string): boolean | undefined {
  const region = endUnloadRegion(gcode);
  if (!region) return undefined;
  const lines = body(gcode, region);
  return lines.length > 0 && lines.every((line) => line.startsWith(';'));
}

export function withEndUnload(gcode: string, disabled: boolean): string {
  const region = endUnloadRegion(gcode);
  if (!region || endUnloadDisabled(gcode) === disabled) return gcode;
  const lines = gcode.split('\n');
  for (let i = region.start + 1; i <= region.end; i++) lines[i] = disabled ? ';' + lines[i] : lines[i].replace(/^;/, '');
  return lines.join('\n');
}
