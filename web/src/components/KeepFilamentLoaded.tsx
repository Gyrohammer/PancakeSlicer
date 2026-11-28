import { Check } from './Check';
import type { Config, ConfigValue } from '../api/types';
import { endUnloadDisabled, withEndUnload } from '../gcode/endFilament';

export const KEEP_LOADED_WIDGET = 'keep filament loaded';
const REASON = 'Only stock gcode is accepted';

const text = (v: ConfigValue | undefined) => Array.isArray(v) ? String(v[0] ?? '') : v == null ? '' : String(v);

export function KeepFilamentLoaded({ config, readOnly, onSet }: { config: Config; readOnly?: boolean; onSet(value: ConfigValue): void }) {
  const gcode = text(config.machine_end_gcode);
  const disabled = endUnloadDisabled(gcode);
  const unknown = disabled === undefined;
  return <Check checked={disabled === true} disabled={readOnly || unknown} title={unknown ? REASON : undefined}
    aria-description={unknown ? REASON : undefined} onCheckedChange={(next) => onSet(withEndUnload(gcode, next))} />;
}
