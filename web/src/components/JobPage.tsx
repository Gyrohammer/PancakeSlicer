import { useEffect, useRef, useState } from 'react';

/** Shape of GET /api/jobs/{id} (see server/jobs.go JobView). */
interface JobView {
  id: string;
  state: string;
  lifecycle_state?: string;
  stage?: string;
  progress?: number;
  created?: string;
  started?: string;
  finished?: string;
  error?: string;
  error_code?: string;
  exit_code?: number;
  download_url?: string;
  filename?: string;
  queue_position?: number;
  eta_seconds?: number;
  result_ready?: boolean;
}

const FINISHED = new Set(['done', 'failed', 'canceled']);
const POLL_MS = 2000;

const styles = {
  page: {
    minHeight: '100vh',
    margin: 0,
    padding: '32px 20px',
    background: '#111418',
    color: '#e8eaed',
    font: '14px/1.5 system-ui, -apple-system, "Segoe UI", Roboto, sans-serif',
  } as const,
  card: {
    maxWidth: '720px',
    margin: '0 auto',
    background: '#1a1f26',
    border: '1px solid #2a323d',
    borderRadius: '12px',
    padding: '24px',
  } as const,
  title: { margin: '0 0 4px', fontSize: '20px', fontWeight: 600 } as const,
  id: { margin: '0 0 20px', color: '#8b96a5', fontFamily: 'ui-monospace, monospace', fontSize: '12px' } as const,
  row: { display: 'flex', justifyContent: 'space-between', padding: '8px 0', borderBottom: '1px solid #232a33' } as const,
  label: { color: '#8b96a5' } as const,
  bar: { height: '8px', borderRadius: '4px', background: '#232a33', overflow: 'hidden', margin: '16px 0 8px' } as const,
  fill: { height: '100%', background: '#4c9aff', transition: 'width 300ms ease' } as const,
  error: { marginTop: '16px', padding: '12px', borderRadius: '8px', background: '#3a1d1d', border: '1px solid #6b2b2b', color: '#ffb4b4' } as const,
  button: {
    display: 'inline-block',
    marginTop: '20px',
    padding: '10px 18px',
    borderRadius: '8px',
    background: '#2f6feb',
    color: '#fff',
    textDecoration: 'none',
    fontWeight: 600,
  } as const,
  link: { color: '#7fb0ff', textDecoration: 'none' } as const,
};

function formatDuration(seconds?: number): string {
  if (seconds === undefined || seconds === null || !isFinite(seconds)) return '—';
  if (seconds < 60) return `${Math.round(seconds)}s`;
  const minutes = Math.floor(seconds / 60);
  return `${minutes}m ${Math.round(seconds % 60)}s`;
}

export function JobPage({ id }: { id: string }) {
  const [job, setJob] = useState<JobView | null>(null);
  const [error, setError] = useState<string | null>(null);
  const timer = useRef<number | null>(null);

  useEffect(() => {
    let cancelled = false;

    const load = async () => {
      try {
        const response = await fetch(`/api/jobs/${encodeURIComponent(id)}`, { headers: { Accept: 'application/json' } });
        if (!response.ok) {
          if (response.status === 404) throw new Error('That job no longer exists. Jobs are kept for a couple of hours after they finish.');
          throw new Error(`The server answered HTTP ${response.status}.`);
        }
        const view = (await response.json()) as JobView;
        if (cancelled) return;
        setJob(view);
        setError(null);
        if (!FINISHED.has(view.state)) {
          timer.current = window.setTimeout(load, POLL_MS);
        }
      } catch (e) {
        if (cancelled) return;
        setError(e instanceof Error ? e.message : String(e));
      }
    };

    load();
    return () => {
      cancelled = true;
      if (timer.current !== null) window.clearTimeout(timer.current);
    };
  }, [id]);

  const state = job?.state ?? 'loading';
  const progress = typeof job?.progress === 'number' ? Math.max(0, Math.min(100, job.progress)) : null;

  return (
    <div style={styles.page}>
      <div style={styles.card}>
        <h1 style={styles.title}>PancakeSlicer job</h1>
        <p style={styles.id}>{id}</p>

        {error && <div style={styles.error}>{error}</div>}

        {!error && !job && <div style={styles.row}><span style={styles.label}>Loading…</span></div>}

        {job && (
          <>
            <div style={styles.row}>
              <span style={styles.label}>State</span>
              <strong>{state}{job.lifecycle_state && job.lifecycle_state !== state ? ` (${job.lifecycle_state})` : ''}</strong>
            </div>
            {job.stage && (
              <div style={styles.row}>
                <span style={styles.label}>Stage</span>
                <span>{job.stage}</span>
              </div>
            )}
            {progress !== null && (
              <>
                <div style={styles.bar}>
                  <div style={{ ...styles.fill, width: `${progress}%` }} />
                </div>
                <div style={styles.row}>
                  <span style={styles.label}>Progress</span>
                  <span>{Math.round(progress)}%</span>
                </div>
              </>
            )}
            {job.queue_position !== undefined && job.queue_position > 0 && (
              <div style={styles.row}>
                <span style={styles.label}>Queue position</span>
                <span>{job.queue_position}</span>
              </div>
            )}
            {job.eta_seconds !== undefined && (
              <div style={styles.row}>
                <span style={styles.label}>Estimated time</span>
                <span>{formatDuration(job.eta_seconds)}</span>
              </div>
            )}
            {job.created && (
              <div style={styles.row}>
                <span style={styles.label}>Created</span>
                <span>{new Date(job.created).toLocaleString()}</span>
              </div>
            )}
            {job.finished && (
              <div style={styles.row}>
                <span style={styles.label}>Finished</span>
                <span>{new Date(job.finished).toLocaleString()}</span>
              </div>
            )}
            {job.exit_code !== undefined && (
              <div style={styles.row}>
                <span style={styles.label}>Exit code</span>
                <span>{job.exit_code}</span>
              </div>
            )}

            {job.error && <div style={styles.error}>{job.error}</div>}

            {job.download_url && (
              <a style={styles.button} href={job.download_url} download={job.filename || undefined}>
                Download {job.filename || 'result'}
              </a>
            )}

            {!FINISHED.has(state) && (
              <p style={{ ...styles.label, marginTop: '20px' }}>This page refreshes automatically.</p>
            )}
          </>
        )}

        <p style={{ marginTop: '24px' }}>
          <a style={styles.link} href="/">Open the slicer</a>
        </p>
      </div>
    </div>
  );
}
