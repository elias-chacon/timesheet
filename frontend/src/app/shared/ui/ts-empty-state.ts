import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/** Estado vazio: título, texto e ações projetadas. */
@Component({
  selector: 'ts-empty-state',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h2>{{ titulo() }}</h2>
    @if (texto()) {
      <p>{{ texto() }}</p>
    }
    <div class="acoes"><ng-content /></div>
  `,
  styles: `
    :host {
      display: flex;
      flex-direction: column;
      align-items: center;
      gap: 8px;
      padding: 48px 24px;
      text-align: center;
    }
    h2 {
      margin: 0;
      color: var(--ts-navy-900);
      font-size: 20px;
      font-weight: 600;
    }
    p {
      margin: 0;
      color: var(--ts-text-muted);
    }
    .acoes {
      display: flex;
      gap: 8px;
      margin-top: 8px;
    }
  `,
})
export class TsEmptyStateComponent {
  readonly titulo = input.required<string>();
  readonly texto = input('');
}
