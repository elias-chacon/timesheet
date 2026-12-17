import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatDialog } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSlideToggleModule } from '@angular/material/slide-toggle';

import { ConfigJira, SituacaoJira, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { Toast } from '../../core/toast';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import {
  ConfigCredencial,
  CredencialApiComponent,
  ResultadoTeste,
} from '../credencial/credencial-api';
import { JiraStatusBadgeComponent } from '../jira/jira-status-badge';
import { abrirAjudaDoToken } from '../jira/jira-token-help-dialog';

/** Bloco de credencial do Jira (RF29): os mesmos textos e ids de antes da extração. */
const CREDENCIAL_JIRA: ConfigCredencial = {
  titulo: 'Jira',
  tituloId: 'sec-jira',
  rotuloUrl: 'URL do Jira',
  placeholderUrl: 'https://empresa.atlassian.net',
  dicaUrl: 'Só https. Caminho depois do site é removido ao salvar.',
  rotuloToken: 'Token de API',
  salvo: 'Token salvo',
  dicaSalvo: 'Token salvo no cofre do sistema. Digite outro só para substituir.',
  dicaNova: 'Guardado no cofre de senhas do sistema, nunca em texto.',
  rotuloAjuda: 'Como criar o token do Jira',
  rotuloRemover: 'Remover token',
  ids: {
    url: 'jira-url',
    token: 'jira-token',
    ajuda: 'ajuda-token',
    remover: 'remover-token',
    testar: 'testar-conexao',
    resultado: 'resultado-conexao',
  },
};

/**
 * Configurações > Jira (RF18): ligar, URL (RN23), e-mail, token de API
 * mascarado com ajuda (RF20), JQL (RN17), situação (RN22), Testar conexão e
 * Remover token. O token digitado vai só para o cofre do sistema e nunca volta
 * do Go (RN20); validação final no Go. O diálogo chama salvar() com as outras abas.
 */
@Component({
  selector: 'app-jira-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    ReactiveFormsModule,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatSlideToggleModule,
    CredencialApiComponent,
    JiraStatusBadgeComponent,
  ],
  template: `
    @if (carregando()) {
      <p class="carregando">Carregando…</p>
    } @else {
      <form [formGroup]="form">
        <app-credencial-api
          [config]="credencial"
          [url]="form.controls.url"
          [token]="form.controls.token"
          [tokenSalvo]="tokenSalvo()"
          [ocupado]="ocupado()"
          [resultado]="resultado()"
          (ajuda)="ajuda()"
          (testar)="testar()"
          (remover)="remover()"
        >
          <app-jira-status-badge selo [situacao]="situacao()" />
          <div cabecalho>
            <mat-slide-toggle data-testid="usar-jira" formControlName="ativo"
              >Usar Jira</mat-slide-toggle
            >
            <p class="hint">
              Sugere suas tasks no campo Ticket da tela de edição. Só leitura: o app nunca altera o
              Jira.
            </p>
          </div>
          <mat-form-field campos appearance="outline">
            <mat-label>E-mail da conta</mat-label>
            <input
              matInput
              type="email"
              formControlName="email"
              data-testid="jira-email"
              autocomplete="off"
            />
          </mat-form-field>

          <mat-form-field appearance="outline" class="jql">
            <mat-label>Filtro (JQL)</mat-label>
            <textarea matInput formControlName="jql" data-testid="jira-jql" rows="3"></textarea>
            <mat-hint
              >Padrão: tasks atribuídas a você atualizadas nos últimos 30 dias (máx. 50).</mat-hint
            >
          </mat-form-field>
          <button mat-button type="button" data-testid="restaurar-jql" (click)="restaurarJql()">
            Restaurar filtro padrão
          </button>
        </app-credencial-api>
      </form>
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    }
  `,
  styles: `
    :host {
      display: block;
    }
    .hint {
      margin: 4px 0 16px 52px;
      color: var(--ts-text-muted);
      font-size: 13px;
    }
    .jql {
      width: 100%;
      margin-top: 12px;
    }
    textarea {
      font-family: var(--ts-font-mono);
      font-size: 13px;
    }
    .erro {
      color: var(--ts-idle-fg);
    }
  `,
})
export class JiraFormComponent {
  private readonly api = inject(TimesheetApi);
  private readonly toast = inject(Toast);
  private readonly dialog = inject(MatDialog);

  protected readonly carregando = signal(true);
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');
  protected readonly tokenSalvo = signal(false);
  protected readonly situacao = signal<SituacaoJira>({
    estado: 'nao-configurado',
    em: '',
    ultimaBoa: '',
    detalhe: '',
  });
  protected readonly resultado = signal<ResultadoTeste | null>(null);
  protected readonly credencial = CREDENCIAL_JIRA;
  private jqlPadrao = '';
  /** Só grava o que veio do Go: falha ao carregar não pode apagar a configuração salva. */
  private carregado = false;

  protected readonly form = inject(FormBuilder).nonNullable.group({
    ativo: [false],
    url: [''],
    email: [''],
    token: [''],
    jql: [''],
  });

  constructor() {
    this.api
      .jira()
      .then((c) => {
        this.preencher(c);
        this.carregado = true;
      })
      .catch((e: unknown) => this.erro.set(mensagemDeErro(e)))
      .finally(() => this.carregando.set(false));
  }

  /** Grava no Go (token novo vai ao cofre) e mostra o que ficou valendo. */
  async salvar(): Promise<void> {
    if (!this.carregado) {
      return;
    }
    this.preencher(await this.api.salvarJira(this.config()));
  }

  protected ajuda(): void {
    abrirAjudaDoToken(this.dialog);
  }

  protected restaurarJql(): void {
    this.form.controls.jql.setValue(this.jqlPadrao);
    this.form.controls.jql.markAsDirty();
  }

  /** Testa com o que está na tela; sem token digitado, usa o salvo (RF18). */
  protected async testar(): Promise<void> {
    this.ocupado.set(true);
    this.resultado.set(null);
    try {
      this.resultado.set({ ok: true, texto: await this.api.testarConexao(this.config()) });
    } catch (e) {
      this.resultado.set({ ok: false, texto: mensagemDeErro(e) });
    } finally {
      this.ocupado.set(false);
    }
  }

  protected async remover(): Promise<void> {
    const ok = await confirmar(this.dialog, {
      titulo: 'Remover token',
      mensagem:
        'Apagar o token do Jira do cofre do sistema? O Jira fica desligado até salvar outro token.',
      confirmar: 'Remover',
      perigo: true,
    });
    if (!ok) {
      return;
    }
    this.ocupado.set(true);
    try {
      this.preencher(await this.api.removerToken());
      this.erro.set('');
      this.toast.sucesso('Token do Jira removido');
    } catch (e) {
      this.toast.erro(e);
    } finally {
      this.ocupado.set(false);
    }
  }

  private config(): ConfigJira {
    const v = this.form.getRawValue();
    return { ...v, tokenSalvo: false, jqlPadrao: '', situacao: this.situacao() };
  }

  private preencher(c: ConfigJira): void {
    this.form.setValue({ ativo: c.ativo, url: c.url, email: c.email, token: '', jql: c.jql });
    this.tokenSalvo.set(c.tokenSalvo);
    this.situacao.set(c.situacao);
    this.jqlPadrao = c.jqlPadrao;
  }
}
