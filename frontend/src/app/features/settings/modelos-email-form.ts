import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { MatButtonModule } from '@angular/material/button';
import { MatChipsModule } from '@angular/material/chips';
import { MatDialog } from '@angular/material/dialog';
import { firstValueFrom } from 'rxjs';

import { Cliente, ModeloEmail, TimesheetApi, mensagemDeErro } from '../../core/timesheet-api';
import { Toast } from '../../core/toast';
import { confirmar } from '../../shared/ui/ts-confirm-dialog';
import { TsCellDef, TsColumn, TsDataTableComponent } from '../../shared/ui/ts-data-table';
import { TsStatusChipComponent } from '../../shared/ui/ts-status-chip';
import { DadosModeloEmail, ModeloEmailFormDialogComponent } from './modelo-email-form-dialog';

/**
 * Configurações > Colaborador > Modelos de e-mail (RF35, RN46): cadastro do
 * app, um modelo por cliente, o mesmo modelo para vários. Lista com os
 * clientes em chips; inserir, editar (botão, duplo clique ou Enter) e excluir
 * gravam na hora, como Destinatários. Cliente sem modelo vira aviso (o envio
 * fica desabilitado para ele).
 */
@Component({
  selector: 'app-modelos-email-form',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [
    MatButtonModule,
    MatChipsModule,
    TsDataTableComponent,
    TsCellDef,
    TsStatusChipComponent,
  ],
  template: `
    <section aria-labelledby="sec-modelos-email">
      <h3 id="sec-modelos-email">Modelos de e-mail</h3>
      <p class="dica">
        Assunto e corpo do e-mail que leva o timesheet, um modelo por cliente. Cada ação grava na
        hora.
      </p>
      <ts-data-table
        [dados]="lista()"
        [colunas]="colunas"
        [chaveLinha]="chave"
        [carregando]="carregando()"
        [tamanhos]="[5, 10]"
        [tamanhoInicial]="5"
        [rotuloTotal]="total()"
        (rowActivate)="editar($event)"
      >
        <div tsTableTitle>
          @if (semModelo().length > 0) {
            <ts-status-chip tipo="idle" data-testid="sem-modelo"
              >Sem modelo: {{ semModelo().join(', ') }}</ts-status-chip
            >
          }
        </div>
        <div tsTableActions>
          <button mat-flat-button type="button" (click)="inserir()">Novo modelo</button>
        </div>
        <ng-template tsCell="clientes" let-m>
          @if (m.clientes.length === 0) {
            <span class="nenhum">Nenhum cliente</span>
          } @else {
            <mat-chip-set [attr.aria-label]="'Clientes de ' + m.nome">
              @for (id of m.clientes; track id) {
                <mat-chip data-testid="chip-cliente-modelo">{{ nomeDe(id) }}</mat-chip>
              }
            </mat-chip-set>
          }
        </ng-template>
        <ng-template tsCell="acoes" let-m>
          <button
            mat-button
            type="button"
            [attr.aria-label]="'Editar ' + m.nome"
            (click)="editar(m)"
          >
            Editar
          </button>
          <button
            mat-button
            type="button"
            class="perigo"
            [attr.aria-label]="'Excluir ' + m.nome"
            (click)="excluir(m)"
          >
            Excluir
          </button>
        </ng-template>
      </ts-data-table>
      @if (erro()) {
        <p class="erro" role="alert">{{ erro() }}</p>
      }
    </section>
  `,
  styles: `
    :host {
      display: block;
      margin-top: 16px;
    }
    h3 {
      margin: 0 0 4px;
      font-size: 14px;
    }
    .dica {
      margin: 0 0 8px;
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    .nenhum {
      color: var(--ts-text-muted);
      font-size: 12px;
    }
    .perigo {
      color: #b3261e;
    }
    .erro {
      margin: 12px 0 0;
      padding: 8px 12px;
      border-radius: var(--ts-radius-sm);
      background: var(--ts-idle-bg);
      color: var(--ts-idle-fg);
    }
  `,
})
export class ModelosEmailFormComponent {
  private readonly api = inject(TimesheetApi);
  private readonly toast = inject(Toast);
  private readonly dialog = inject(MatDialog);

  protected readonly colunas: TsColumn<ModeloEmail>[] = [
    { chave: 'nome', rotulo: 'Modelo', largura: '22%' },
    { chave: 'assunto', rotulo: 'Assunto', largura: '30%' },
    { chave: 'clientes', rotulo: 'Clientes', largura: '30%' },
    { chave: 'acoes', rotulo: '', largura: '18%', alinhamento: 'direita' },
  ];
  protected readonly chave = (m: ModeloEmail) => m.id;

  protected readonly lista = signal<ModeloEmail[]>([]);
  protected readonly clientes = signal<Cliente[]>([]);
  protected readonly carregando = signal(true);
  protected readonly erro = signal('');
  private readonly nomes = computed(() => new Map(this.clientes().map((c) => [c.id, c.nome])));
  /** Clientes sem modelo: o envio fica desabilitado para eles (RN46). */
  protected readonly semModelo = computed(() => {
    const comModelo = new Set(this.lista().flatMap((m) => m.clientes));
    return this.clientes()
      .filter((c) => !comModelo.has(c.id))
      .map((c) => c.nome);
  });
  protected readonly total = computed(() => {
    const n = this.lista().length;
    return `${n} ${n === 1 ? 'modelo' : 'modelos'}`;
  });

  constructor() {
    void this.recarregar();
  }

  protected nomeDe(id: number): string {
    return this.nomes().get(id) ?? `Cliente ${id}`;
  }

  protected inserir(): Promise<void> {
    return this.abrirFormulario(null);
  }

  protected editar(m: ModeloEmail): Promise<void> {
    return this.abrirFormulario(m);
  }

  protected async excluir(m: ModeloEmail): Promise<void> {
    const ficam = m.clientes.map((id) => this.nomeDe(id));
    const aviso =
      ficam.length === 0
        ? ''
        : ` ${ficam.join(', ')} ${ficam.length === 1 ? 'fica' : 'ficam'} sem modelo até amarrar outro.`;
    const ok = await confirmar(this.dialog, {
      titulo: 'Excluir modelo de e-mail',
      mensagem: `Excluir o modelo ${m.nome}?${aviso}`,
      confirmar: 'Excluir',
      perigo: true,
    });
    if (!ok) {
      return;
    }
    try {
      await this.api.excluirModeloEmail(m.id);
      this.toast.sucesso(`Modelo ${m.nome} excluído`);
      await this.recarregar();
    } catch (e) {
      this.toast.erro(e);
    }
  }

  private async abrirFormulario(m: ModeloEmail | null): Promise<void> {
    const ref = this.dialog.open<ModeloEmailFormDialogComponent, DadosModeloEmail, ModeloEmail>(
      ModeloEmailFormDialogComponent,
      {
        data: { modelo: m, clientes: this.clientes(), modelos: this.lista() },
        width: '760px',
        maxWidth: 'calc(100vw - 32px)',
      },
    );
    if (await firstValueFrom(ref.afterClosed())) {
      await this.recarregar();
    }
  }

  private async recarregar(): Promise<void> {
    try {
      const [lista, clientes] = await Promise.all([this.api.modelosEmail(), this.api.clientes()]);
      this.lista.set(lista);
      this.clientes.set(clientes.clientes);
      this.erro.set('');
    } catch (e) {
      this.erro.set(mensagemDeErro(e));
    } finally {
      this.carregando.set(false);
    }
  }
}
