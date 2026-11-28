import type { SpatulaStatus } from './connections';

const LABEL = { offline: 'Spatula offline', online: 'Detection on', paused: 'Detection off' } as const;
type Tone = keyof typeof LABEL;

export function SpatulaChip({ spatula, printer }: { spatula: SpatulaStatus | null; printer: string }) {
  if (!spatula?.configured || spatula.printer !== printer || !spatula.url) return null;
  const tone: Tone = !spatula.up ? 'offline' : spatula.enabled ? 'online' : 'paused';
  const detail = [!spatula.up ? 'not reachable' : spatula.dry_run ? 'dry run, no action will be taken' : undefined,
    spatula.build && `build ${spatula.build}`].filter(Boolean).join('; ');
  return <a className="device-spatula" href={spatula.url} target="_blank" rel="noreferrer noopener"
    title={`${LABEL[tone]}${detail ? ` (${detail})` : ''}. Open ${spatula.url}`}>
    <span className="device-spatula-dot" data-tone={tone} aria-hidden="true" />{LABEL[tone]}
  </a>;
}
