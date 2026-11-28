import { useStore } from '../state/store';
import { SpatulaChipView } from './SpatulaChipView';

export function SpatulaChip() {
  return <SpatulaChipView spatula={useStore((s) => s.printerConnections.spatula)}/>;
}
