import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { MatDialog } from '@angular/material/dialog';

import { SituacaoJira } from '../../core/timesheet-api';
import {
  CredencialSituacaoComponent,
  VisaoSituacao,
  quando,
} from '../credencial/credencial-situacao';
import { abrirAjudaDoToken } from './jira-token-help-dialog';

export { quando } from '../credencial/credencial-situacao';

/** Texto e cor da situação do Jira (RN22). */
export function textoDaSituacao(s: SituacaoJira): VisaoSituacao {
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
 * Situação do Jira/token (RN22) no selo comum das credenciais (RF29). "Token
 * inválido ou expirado" e "Não configurado" abrem a ajuda do token (RF20).
 */
@Component({
  selector: 'app-jira-status-badge',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [CredencialSituacaoComponent],
  template: `<app-credencial-situacao
    testid="situacao-jira"
    [visao]="visao()"
    [titulo]="situacao().detalhe"
    (ajuda)="ajuda()"
  />`,
  styles: `
    :host {
      display: inline-flex;
    }
  `,
})
export class JiraStatusBadgeComponent {
  private readonly dialog = inject(MatDialog);
  readonly situacao = input.required<SituacaoJira>();

  protected readonly visao = computed(() => textoDaSituacao(this.situacao()));

  protected ajuda(): void {
    abrirAjudaDoToken(this.dialog);
  }
}
