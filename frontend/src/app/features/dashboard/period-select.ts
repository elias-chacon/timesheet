import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { MatSelectModule } from '@angular/material/select';

import { ResumoPlanilha } from '../../core/timesheet-api';
import { TsEnviadaComponent } from '../../shared/ui/ts-enviada';

/** Combobox de planilhas (RF05); a mais recente vem marcada. */
@Component({
  selector: 'app-period-select',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatSelectModule, TsEnviadaComponent],
  template: `
    <mat-select
      [value]="selecionada()"
      (selectionChange)="selecionar.emit($event.value)"
      aria-label="Período da planilha"
      panelWidth="auto"
    >
      <mat-select-trigger
        >{{ selecionadaResumo()?.titulo }}<ts-enviada [planilha]="selecionadaResumo()"
      /></mat-select-trigger>
      @for (p of planilhas(); track p.id; let primeira = $first) {
        <mat-option [value]="p.id">
          {{ p.titulo }}<ts-enviada [planilha]="p" />
          @if (primeira) {
            <span class="recente"> mais recente</span>
          }
        </mat-option>
      }
    </mat-select>
  `,
  styles: `
    :host {
      display: block;
      flex: none;
      width: 240px;
    }
    mat-select {
      box-sizing: border-box; /* padding e borda dentro dos 240 px: não invade o botão ao lado */
      padding: 6px 12px;
      border: 1px solid var(--ts-border);
      border-radius: var(--ts-radius-sm);
      background: var(--ts-surface);
      font-variant-numeric: tabular-nums;
    }
    .recente {
      margin-left: 8px;
      color: var(--ts-blue-600);
      font-size: 12px;
    }
  `,
})
export class PeriodSelectComponent {
  readonly planilhas = input.required<readonly ResumoPlanilha[]>();
  readonly selecionada = input<number | null>(null);
  readonly selecionar = output<number>();

  /** Gatilho mostra só o período (e o ✅), sem o selo "mais recente" da lista. */
  protected readonly selecionadaResumo = computed(() =>
    this.planilhas().find((p) => p.id === this.selecionada()),
  );
}
