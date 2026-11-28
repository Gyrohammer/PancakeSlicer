import type { SpatulaStatus } from './connections';

type Tone = 'online' | 'paused' | 'error' | 'offline';

const PRINTING = new Set(['printing', 'paused', 'busy']);

function read(s: SpatulaStatus): { label: string; tone: Tone; detail: string } {
  if (!s.up) return { label: 'Spatula offline', tone: 'offline', detail: 'the failure detector is not reachable' };
  if (!s.enabled) return { label: 'Detection off', tone: 'paused', detail: 'failure detection is switched off' };
  if (s.triggered) return { label: 'Print stopped', tone: 'error', detail: `spatula sent ${s.triggered}` };
  const top = s.top_confidence ? ` (top confidence ${s.top_confidence.toFixed(2)})` : '';
  if (s.positive) return { label: 'Failure spotted', tone: 'error',
    detail: `${s.detections} detection(s)${top}${s.consecutive > 1 ? `, ${s.consecutive} frames in a row` : ''}` };
  const printing = PRINTING.has(s.state ?? '');
  if (printing && s.checked) return { label: 'Print OK', tone: 'online', detail: 'the last scored frame was clear' };
  if (printing) return { label: 'Watching', tone: 'online', detail: 'no scored frame yet' };
  return { label: 'Detection on', tone: 'online', detail: `armed; the printer is ${s.state || 'idle'}` };
}

export function SpatulaChipView({ spatula }: { spatula: SpatulaStatus | null }) {
  if (!spatula?.configured) return null;
  const { label, tone, detail } = read(spatula);
  const notes = [detail, spatula.dry_run && 'dry run: no action will be sent', spatula.build && `build ${spatula.build}`]
    .filter(Boolean).join('; ');
  return <a className="spatula-chip" data-tone={tone} href={spatula.url} target="_blank" rel="noreferrer noopener"
    aria-label={`Failure detection: ${label}. ${notes}. Open the detector dashboard`}
    title={`Failure detection: ${label} — ${notes}. Open ${spatula.url}`}>
    <span className="spatula-chip-dot" aria-hidden="true"/>{label}
  </a>;
}
