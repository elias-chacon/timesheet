import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { MatDialog } from '@angular/material/dialog';

import { SituacaoJira } from '../../core/timesheet-api';
import { TsChipTipo, TsStatusChipComponent } from '../../shared/ui/ts-status-chip';
import { abrirAjudaDoToken } from './jira-token-help-dialog';

/** "14:05" se for hoje; senão "02/12 14:05" (hora local). Vazio se não houver data. */
export function quando(rfc3339: string, hoje = new Date()): string {
  if (!rfc3339) {
    return '';
  }
  const d = new Date(rfc3339);
  if (Number.isNaN(d.getTime())) {
    return '';
  }
  const dois = (n: number) => String(n).padStart(2, '0');
  const hora = `${dois(d.getHours())}:${dois(d.getMinutes())}`;
  return d.toDateString() === hoje.toDateString()
    ? hora
    : `${dois(d.getDate())}/${dois(d.getMonth() + 1)} ${hora}`;
}

/** Texto e cor da situação do Jira (RN22). */
export function textoDaSituacao(s: SituacaoJira): {
  texto: string;
  tipo: TsChipTipo;
  ajuda: boolean;
} {
  switch (s.estado) {
    case 'conectado': {
      const em = quando(s.em || s.ultimaBoa);
      return { texto: em ? `Conectado ${em}` : 'Conectado', tipo: 'success', ajuda: false };
    }
    case 'token-invalido':
      return { texto: 'Token inválido ou expirado', tipo: 'idle', ajuda: true };
    case 'sem-acesso':
      return { texto: 'Sem acesso ao site', tipo: 'idle', ajuda: false };
    case 'sem-resposta': {
      const boa = quando(s.ultimaBoa);
      return {
        texto: boa ? `Jira sem resposta · última consulta ${boa}` : 'Jira sem resposta',
        tipo: 'weekend',
        ajuda: false,
      };
    }
    case 'consultando':
      return { texto: 'Consultando o Jira…', tipo: 'info', ajuda: false };
  }
  return { texto: 'Não configurado', tipo: 'weekend', ajuda: true };
}

/**
 * Situação do Jira/token (RN22) com TsStatusChip. "Token inválido ou expirado"
 * e "Não configurado" viram botão que abre a ajuda do token (RF20).
 */
@Component({
  selector: 'app-jira-status-badge',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [TsStatusChipComponent],
  template: `
    @let v = visao();
    @if (v.ajuda) {
      <button
        type="button"
        class="botao"
        data-testid="situacao-jira"
        [title]="titulo()"
        (click)="ajuda()"
      >
        <ts-status-chip [tipo]="v.tipo"
          >{{ v.texto }} <span class="icone" aria-hidden="true">?</span></ts-status-chip
        >
      </button>
    } @else {
      <ts-status-chip data-testid="situacao-jira" [tipo]="v.tipo" [title]="titulo()">{{
        v.texto
      }}</ts-status-chip>
    }
  `,
  styles: `
    :host {
      display: inline-flex;
    }
    .botao {
      padding: 0;
      border: 0;
      background: none;
      cursor: pointer;
      font: inherit;
    }
    .botao ts-status-chip {
      text-decoration: underline;
    }
    .icone {
      display: inline-grid;
      place-items: center;
      width: 16px;
      height: 16px;
      border-radius: 50%;
      box-shadow: inset 0 0 0 1px currentColor;
      font-size: 11px;
    }
  `,
})
export class JiraStatusBadgeComponent {
  private readonly dialog = inject(MatDialog);
  readonly situacao = input.required<SituacaoJira>();

  protected readonly visao = computed(() => textoDaSituacao(this.situacao()));
  /** Motivo técnico curto (sem segredo) para quem passar o mouse. */
  protected readonly titulo = computed(() => this.situacao().detalhe || this.visao().texto);

  protected ajuda(): void {
    abrirAjudaDoToken(this.dialog);
  }
}
