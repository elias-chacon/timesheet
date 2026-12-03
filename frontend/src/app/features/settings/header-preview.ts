import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** Letra da coluna (0 → A, 25 → Z, 26 → AA). */
export function letraDaColuna(indice: number): string {
  let letra = '';
  for (let n = indice + 1; n > 0; n = Math.floor((n - 1) / 26)) {
    letra = String.fromCharCode(65 + ((n - 1) % 26)) + letra;
  }
  return letra;
}

/** Colunas da tabela (Data … Tarefa, Padrão da Planilha). */
const COLUNAS_DA_TABELA = 9;

/** Pré-visualização do cabeçalho da planilha (RF11, linhas 3 a 6; RN06). */
@Component({
  selector: 'app-header-preview',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="folha" data-testid="previa-cabecalho">
      <div class="logo">
        @if (logo()) {
          <img [src]="logo()" alt="Logo" />
        } @else {
          <span>sem logo</span>
        }
      </div>
      <div class="titulo">{{ titulo() || 'Título' }}</div>
      @for (l of linhas(); track l.rotulo) {
        <div class="rotulo">{{ l.rotulo }}</div>
        <div class="valor">{{ l.valor || '—' }}</div>
      }
    </div>
    <p class="posicao" data-testid="posicao-cabecalho">{{ posicao() }}</p>
  `,
  styles: `
    .folha { display: grid; grid-template-columns: 120px 1fr; border: 1px solid var(--ts-border); background: #fff; font-family: Calibri, 'Segoe UI', sans-serif; }
    .folha > div { padding: 4px 10px; border-right: 1px solid var(--ts-border); border-bottom: 1px solid var(--ts-border); }
    .logo { display: flex; align-items: center; justify-content: center; min-height: 56px; color: var(--ts-text-muted); font-size: 12px; }
    .logo img { max-width: 108px; max-height: 57px; object-fit: contain; }
    .titulo { display: flex; align-items: center; justify-content: center; font-size: 22px; font-weight: 700; color: #000; }
    .rotulo { text-align: right; font-weight: 700; font-size: 12px; }
    .valor { text-align: center; font-weight: 700; font-size: 14px; }
    .posicao { margin: 6px 0 0; color: var(--ts-text-muted); font-size: 12px; }
  `,
})
export class HeaderPreviewComponent {
  readonly logo = input('');
  readonly titulo = input('');
  readonly colunaInicial = input('B');
  /** Rótulo e valor das linhas 4 a 6 (Colaborador, Projeto, Perfil). */
  readonly linhas = input<{ rotulo: string; valor: string }[]>([]);

  protected readonly posicao = computed(() => {
    const inicio = Math.max(0, (this.colunaInicial() || 'B').charCodeAt(0) - 65);
    const fim = letraDaColuna(inicio + COLUNAS_DA_TABELA - 1);
    const primeira = letraDaColuna(inicio);
    return `Cabeçalho em ${primeira}3:${fim}6; tabela de ${primeira} a ${fim}, a partir da linha 7.`;
  });
}
