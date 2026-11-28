import { clearPlate, importFiles } from './actions';
import { readAsset } from './persist/service';
import { getState } from './state/store';
import { leaveDocument, newDocument } from './state/history';

/**
 * A CAD add-in exports a model, stores it with PUT /api/assets/<key>, and opens
 * the app with ?import=<key>&name=<file>. The model then loads through the same
 * path as a dropped file, so it lands on the plate with the usual placement,
 * meshing and auto-save, and the user slices as normal in the browser.
 *
 * The request is read once, when this module is first evaluated. That happens
 * before the app boots, and booting rewrites the address bar to the current
 * route — reading it later would find the parameters already gone.
 */

function readRequest(): { key: string; name: string } | null {
  const query = new URLSearchParams(location.search);
  const key = query.get('import');
  if (!key) return null;
  return { key, name: query.get('name') || 'model.stl' };
}

const requested = readRequest();

/** True when the address bar asked for an import. */
export const hasPendingImport = () => requested !== null;

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * An import needs the printer's bed shape, which only exists once the app has
 * resolved the printer and its profiles. That happens after `loading` clears.
 */
async function waitUntilReady(timeoutMs = 60000): Promise<boolean> {
  const deadline = Date.now() + timeoutMs;
  for (;;) {
    const state = getState();
    if (!state.loading && (state.resolved.state === 'ready' || state.resolved.state === 'failed')) return true;
    if (Date.now() >= deadline) return false;
    await sleep(200);
  }
}

export async function openPendingImport(): Promise<boolean> {
  if (!requested) return false;

  const blob = await readAsset(requested.key);
  if (!blob) return false;

  // An import needs the printer's bed shape, which only exists once the app has
  // resolved the printer and its profiles. On a cold first boot that can lag
  // behind the load, so keep trying rather than dropping the model on the floor.
  for (let attempt = 0; attempt < 30; attempt++) {
    await waitUntilReady(5000);

    // The add-in means "here is a fresh model", so start from an empty plate
    // rather than dropping it into whatever project the browser last had open.
    leaveDocument();
    clearPlate(false);
    newDocument(true);

    const added = await importFiles([new File([blob], requested.name)]);
    if (added > 0) return true;
    await sleep(2000);
  }
  return false;
}
