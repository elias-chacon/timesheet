import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** O que o selo precisa: para quem e quando foi o último envio (RN49). */
export interface EnvioDaPlanilha {
  enviadaPara: string;
  enviadaEm: string;
}

/**
 * Selo ✅ de planilha enviada (RF38), depois do título: texto alternativo e
 * dica "enviado para <e-mail> em <dd/mm/aaaa hh:mm>". Nunca enviada: nada.
 */
@Component({
  selector: 'ts-enviada',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (texto(); as t) {
      <span class="enviada" role="img" data-testid="enviada" [attr.aria-label]="t" [attr.title]="t"
        >✅</span
      >
    }
  `,
  styles: `
    :host {
      display: inline;
    }
    .enviada {
      margin-left: 6px;
      font-size: 0.9em;
      cursor: default;
    }
  `,
})
export class TsEnviadaComponent {
  readonly planilha = input<EnvioDaPlanilha | null | undefined>(null);

  protected readonly texto = computed(() => {
    const p = this.planilha();
    if (!p?.enviadaPara) {
      return '';
    }
    return `enviado para ${p.enviadaPara}${p.enviadaEm ? ` em ${p.enviadaEm}` : ''}`;
  });
}
