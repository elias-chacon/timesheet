import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCheckboxModule } from '@angular/material/checkbox';
import { MatDialog, MatDialogModule } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';

import { Cliente, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';
import { ClienteStore } from './cliente-store';

/** Tamanho máximo do nome (domain.MaxNomeCliente). */
const MAX_NOME = 60;

/**
 * Clientes (RF21, RN27): incluir (com cópia do padrão da planilha do cliente
 * atual ou em branco), selecionar, renomear e excluir com confirmação. Cada
 * ação grava na hora, como em Destinatários.
 */
@Component({
  selector: 'app-clientes-dialog',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    FormsModule,
    MatButtonModule,
    MatCheckboxModule,
    MatDialogModule,
    MatFormFieldModule,
    MatInputModule,
    TsStatusChipComponent,
  ],
  template: `
    <h2 mat-dialog-title>Clientes</h2>
    <mat-dialog-content class="corpo">
      <p class="dica">
        Cada cliente tem o próprio padrão da planilha, período, planilhas, Projetos/Sistemas,
        destinatários e Jira. Notificações, Sistema, feriados nacionais e férias valem para todos.
      </p>

      <form class="novo" (ngSubmit)="incluir()">
        <mat-form-field appearance="outline" subscriptSizing="dynamic">
          <mat-label>Novo cliente</mat-label>
          <input
            matInput
            name="novo"
            autocomplete="off"
            data-testid="novo-cliente"
            [maxlength]="maxNome"
            [(ngModel)]="novo"
          />
        </mat-form-field>
        <mat-checkbox name="copiar" [(ngModel)]="copiar">
          Copiar o padrão da planilha de {{ clientes.nomeSelecionado() }}
        </mat-checkbox>
        <button mat-flat-button type="submit" [disabled]="ocupado() || !novo.trim()">
          Incluir
        </button>
      </form>

      <ul class="lista" aria-label="Clientes">
        @for (c of clientes.clientes(); track c.id) {
          <li [attr.data-testid]="'cliente-' + c.nome">
            @if (renomeando() === c.id) {
              <form class="renomear" (ngSubmit)="renomear(c)">
                <mat-form-field appearance="outline" subscriptSizing="dynamic">
                  <mat-label>Nome</mat-label>
                  <input
                    matInput
                    name="nome"
                    autocomplete="off"
                    [maxlength]="maxNome"
                    [(ngModel)]="nome"
                  />
                </mat-form-field>
                <button mat-flat-button type="submit" [disabled]="ocupado() || !nome.trim()">
                  Salvar
                </button>
                <button mat-button type="button" (click)="renomeando.set(null)">Cancelar</button>
              </form>
            } @else {
              <span class="nome">{{ c.nome }}</span>
              <span class="planilhas">{{ planilhas(c) }}</span>
              @if (c.id === clientes.selecionado()) {
                <ts-status-chip tipo="info">Selecionado</ts-status-chip>
              } @else {
                <button mat-button type="button" [disabled]="ocupado()" (click)="selecionar(c)">
                  Selecionar
                </button>
              }
              <span class="espaco"></span>
              <button
                mat-button
                type="button"
                [attr.aria-label]="'Renomear ' + c.nome"
                (click)="editar(c)"
              >
                Renomear
              </button>
              <button
                mat-button
                type="button"
                class="perigo"
                [attr.aria-label]="'Excluir ' + c.nome"
                [disabled]="ocupado() || !clientes.varios()"
                (click)="excluir(c)"
              >
                Excluir
              </button>
            }
          </li>
        }
      </ul>

      @if (aviso()) {
        <p class="aviso" role="status">{{ aviso() }}</p>
      }
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" mat-dialog-close>Fechar</button>
    </mat-dialog-actions>
  `,
  styles: `
    .corpo {
      min-width: 560px;
      min-height: 280px;
    }
    .dica {
      margin: 0 0 16px;
      color: var(--ts-text-muted, #5b6472);
      font-size: 13px;
    }
    .novo,
    .renomear,
    li {
      display: flex;
      align-items: center;
      gap: 12px;
    }
    .novo {
      flex-wrap: wrap;
      margin-bottom: 16px;
    }
    .lista {
      margin: 0;
      padding: 0;
      list-style: none;
      border-top: 1px solid var(--ts-border);
    }
    li {
      min-height: 48px;
      padding: 4px 0;
      border-bottom: 1px solid var(--ts-border);
    }
    .nome {
      font-weight: 600;
    }
    .planilhas {
      color: var(--ts-text-muted, #5b6472);
      font-size: 12px;
    }
    .espaco {
      flex: 1;
    }
    .perigo {
      color: #b3261e;
    }
    .aviso,
    .erro {
      margin: 12px 0 0;
      padding: 8px 12px;
      border-radius: var(--ts-radius-sm);
    }
    .aviso {
      background: var(--ts-blue-50);
      color: var(--ts-navy-900);
    }
    .erro {
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
    }
  `,
})
export class ClientesDialogComponent {
  private readonly api = inject(TimesheetApi);
  private readonly dialog = inject(MatDialog);
  protected readonly clientes = inject(ClienteStore);

  protected readonly maxNome = MAX_NOME;
  protected novo = '';
  protected copiar = true;
  protected nome = '';
  protected readonly renomeando = signal<number | null>(null);
  protected readonly ocupado = signal(false);
  protected readonly erro = signal('');
  protected readonly aviso = signal('');

  constructor() {
    void this.executar(() => this.clientes.carregar());
  }

  protected planilhas(c: Cliente): string {
    return c.planilhas === 1 ? '1 planilha' : `${c.planilhas} planilhas`;
  }

  /** Inclui e já seleciona o novo cliente, para configurar o padrão dele. */
  protected incluir(): Promise<void> {
    return this.executar(async () => {
      const nome = this.novo.trim();
      const id = await this.api.criarCliente(nome, this.copiar);
      await this.clientes.selecionar(id);
      this.novo = '';
      this.aviso.set(
        `${nome} incluído e selecionado. Confira o padrão da planilha em Configurações.`,
      );
    });
  }

  protected selecionar(c: Cliente): Promise<void> {
    return this.executar(async () => {
      await this.clientes.selecionar(c.id);
      this.aviso.set(`${c.nome} selecionado.`);
    });
  }

  protected editar(c: Cliente): void {
    this.nome = c.nome;
    this.renomeando.set(c.id);
  }

  protected renomear(c: Cliente): Promise<void> {
    return this.executar(async () => {
      await this.api.renomearCliente(c.id, this.nome);
      this.renomeando.set(null);
      await this.clientes.carregar();
    });
  }

  /** Confirma com o que será apagado (RN27); não há como desfazer. */
  protected async excluir(c: Cliente): Promise<void> {
    const ok = await confirmar(this.dialog, {
      titulo: 'Excluir cliente',
      mensagem:
        `Excluir ${c.nome}? ${this.planilhas(c)} com todos os lançamentos, o padrão da planilha, ` +
        `os Projetos/Sistemas, os destinatários e o Jira dele serão apagados. Não dá para desfazer.`,
      confirmar: 'Excluir',
      perigo: true,
    });
    if (!ok) {
      return;
    }
    await this.executar(async () => {
      await this.clientes.atualizado(await this.api.excluirCliente(c.id));
      this.aviso.set(`${c.nome} excluído.`);
    });
  }

  private async executar(acao: () => Promise<void>): Promise<void> {
    this.ocupado.set(true);
    this.erro.set('');
    this.aviso.set('');
    try {
      await acao();
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    } finally {
      this.ocupado.set(false);
    }
  }
}
