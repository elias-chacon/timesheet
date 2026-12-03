import { NgTemplateOutlet } from '@angular/common';
import {
  ChangeDetectionStrategy,
  Component,
  Directive,
  OnDestroy,
  TemplateRef,
  computed,
  contentChildren,
  inject,
  input,
  linkedSignal,
  output,
  signal,
} from '@angular/core';
import { MatPaginatorModule, PageEvent } from '@angular/material/paginator';
import { MatTableModule } from '@angular/material/table';

import { TsInlineEditCellComponent } from './ts-inline-edit-cell';

/** Coluna do datatable: o que mostrar e se a célula é editável inline. */
export interface TsColumn<T> {
  chave: string;
  rotulo: string;
  largura?: string;
  alinhamento?: 'esquerda' | 'direita';
  /** Texto da célula sem template; padrão: propriedade `chave` da linha. */
  valor?: (linha: T) => string;
  editavel?: 'texto' | 'selecao';
  opcoes?: readonly string[];
  maximo?: number;
  classe?: string;
}

/** Salvamento de uma célula editada inline. */
export interface TsCellSave<T> {
  linha: T;
  chave: string;
  valor: string;
}

/** Template de célula: `<ng-template tsCell="ticket" let-linha>`. */
@Directive({ selector: 'ng-template[tsCell]' })
export class TsCellDef {
  readonly tsCell = input.required<string>();
  readonly template = inject<TemplateRef<{ $implicit: unknown }>>(TemplateRef);
}

/** Atraso para separar clique (editar) de duplo clique (abrir linha). */
const ATRASO_CLIQUE_MS = 250;

/**
 * Datatable genérico: mat-table + mat-paginator configurado por colunas, com
 * edição inline, duplo clique/Enter para abrir a linha e estados carregando/vazio.
 * Slots: `[tsTableTitle]` e `[tsTableActions]`.
 */
@Component({
  selector: 'ts-data-table',
  changeDetection: ChangeDetectionStrategy.OnPush,
  imports: [MatTableModule, MatPaginatorModule, NgTemplateOutlet, TsInlineEditCellComponent],
  templateUrl: './ts-data-table.html',
  styleUrl: './ts-data-table.scss',
})
export class TsDataTableComponent<T> implements OnDestroy {
  readonly dados = input.required<readonly T[]>();
  readonly colunas = input.required<readonly TsColumn<T>[]>();
  readonly chaveLinha = input.required<(linha: T) => number | string>();
  readonly classeLinha = input<(linha: T) => string>(() => '');
  readonly carregando = input(false);
  readonly textoVazio = input('Nada para mostrar.');
  readonly tamanhos = input<readonly number[]>([10, 20, 31]);
  readonly tamanhoInicial = input(10);
  readonly rotuloTotal = input('');

  readonly rowActivate = output<T>();
  readonly rowSave = output<TsCellSave<T>>();

  private readonly templates = contentChildren(TsCellDef);
  protected readonly tamanho = linkedSignal(() => this.tamanhoInicial());
  protected readonly pagina = signal(0);
  protected readonly editando = signal<{ chave: number | string; coluna: string } | null>(null);
  private clique?: ReturnType<typeof setTimeout>;

  protected readonly chaves = computed(() => this.colunas().map((c) => c.chave));
  protected readonly visiveis = computed(() => {
    const inicio = this.pagina() * this.tamanho();
    return this.dados().slice(inicio, inicio + this.tamanho());
  });
  protected readonly esqueleto = Array.from({ length: 8 }, (_, i) => i);

  /** Vai para a página que contém o índice (ex.: clique na faixa de dias). */
  mostrarIndice(indice: number): void {
    if (indice >= 0) {
      this.pagina.set(Math.floor(indice / this.tamanho()));
    }
  }

  protected template(chave: string): TemplateRef<{ $implicit: unknown }> | null {
    return this.templates().find((t) => t.tsCell() === chave)?.template ?? null;
  }

  protected texto(linha: T, coluna: TsColumn<T>): string {
    if (coluna.valor) {
      return coluna.valor(linha);
    }
    const v = (linha as Record<string, unknown>)[coluna.chave];
    return v === null || v === undefined ? '' : String(v);
  }

  protected emEdicao(linha: T, coluna: TsColumn<T>): boolean {
    const e = this.editando();
    return e !== null && e.coluna === coluna.chave && e.chave === this.chaveLinha()(linha);
  }

  protected clicar(linha: T, coluna: TsColumn<T>): void {
    if (!coluna.editavel || this.emEdicao(linha, coluna)) {
      return;
    }
    clearTimeout(this.clique);
    this.clique = setTimeout(
      () => this.editando.set({ chave: this.chaveLinha()(linha), coluna: coluna.chave }),
      ATRASO_CLIQUE_MS,
    );
  }

  protected ativar(linha: T): void {
    clearTimeout(this.clique);
    this.editando.set(null);
    this.rowActivate.emit(linha);
  }

  protected teclaNaLinha(evento: Event, linha: T): void {
    if (evento.target === evento.currentTarget) {
      this.ativar(linha);
    }
  }

  protected salvar(linha: T, coluna: TsColumn<T>, valor: string): void {
    this.editando.set(null);
    if (valor !== this.texto(linha, coluna)) {
      this.rowSave.emit({ linha, chave: coluna.chave, valor });
    }
  }

  protected cancelar(): void {
    this.editando.set(null);
  }

  protected mudarPagina(evento: PageEvent): void {
    this.tamanho.set(evento.pageSize);
    this.pagina.set(evento.pageIndex);
  }

  ngOnDestroy(): void {
    clearTimeout(this.clique);
  }
}
