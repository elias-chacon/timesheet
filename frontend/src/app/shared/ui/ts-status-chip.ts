import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/** Tipos de chip do Design do Dashboard. */
export type TsChipTipo = 'absence' | 'weekend' | 'idle' | 'info' | 'success';

/** Chip de situação (ausência, fim de semana, sem lançamento, informação, sucesso). */
@Component({
  selector: 'ts-status-chip',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class]': '"chip " + tipo()' },
  template: '<ng-content />',
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: 4px;
      padding: 2px 10px;
      border-radius: 999px;
      font-size: 12px;
      font-weight: 600;
      line-height: 20px;
      white-space: nowrap;
    }
    :host(.absence) {
      background: var(--ts-absence-bg);
      color: var(--ts-absence-fg);
    }
    :host(.weekend) {
      background: var(--ts-surface);
      color: var(--ts-text-muted);
      box-shadow: inset 0 0 0 1px var(--ts-border);
    }
    :host(.idle) {
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
    }
    :host(.info) {
      background: var(--ts-blue-50);
      color: var(--ts-navy-900);
    }
    :host(.success) {
      background: var(--ts-absence-bg);
      color: var(--ts-absence-fg);
    }
  `,
})
export class TsStatusChipComponent {
  readonly tipo = input<TsChipTipo>('info');
}
