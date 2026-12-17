import {
  AfterViewInit,
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  OnDestroy,
  ViewEncapsulation,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import type Quill from 'quill';

import { logoComoDataUrl } from '../imagem';

/** Barra do editor: o que o e-mail aceita (domain.politicaHTML, RF35). */
const BARRA = [
  ['bold', 'italic', 'underline'],
  [{ list: 'ordered' }, { list: 'bullet' }],
  [{ color: [] }, { background: [] }],
  [{ align: [] }],
  ['link', 'image'],
  ['clean'],
];

/**
 * Editor HTML reaproveitável (RF35), sobre o Quill 2: negrito, itálico,
 * listas, cores, alinhamento, link e imagem por arquivo, Ctrl+V ou arrastar.
 * Imagens viram data URL PNG ou JPG até 2 MB, como a logo (RN47). O HTML
 * sai por `mudou` (listas como <ul>/<ol>); o Go limpa e confere ao salvar.
 */
@Component({
  selector: 'ts-html-editor',
  changeDetection: ChangeDetectionStrategy.OnPush,
  encapsulation: ViewEncapsulation.None,
  template: `
    <div class="ts-html-editor" [attr.data-testid]="testid()">
      <div #area></div>
    </div>
    @if (erro()) {
      <p class="ts-html-editor-erro" role="alert">{{ erro() }}</p>
    }
  `,
  styles: `
    .ts-html-editor .ql-toolbar.ql-snow {
      border-color: var(--ts-border);
      border-radius: var(--ts-radius-sm) var(--ts-radius-sm) 0 0;
    }
    .ts-html-editor .ql-container.ql-snow {
      border-color: var(--ts-border);
      border-radius: 0 0 var(--ts-radius-sm) var(--ts-radius-sm);
      font-family: var(--ts-font);
      font-size: 13px;
    }
    .ts-html-editor .ql-editor {
      min-height: 160px;
      max-height: 320px;
    }
    .ts-html-editor .ql-editor img {
      max-width: 100%;
    }
    .ts-html-editor-erro {
      margin: 4px 0 0;
      color: var(--ts-idle-fg);
      font-size: 12px;
    }
  `,
})
export class TsHtmlEditorComponent implements AfterViewInit, OnDestroy {
  /** HTML inicial; mudanças depois de criado não são reaplicadas (o editor é a fonte). */
  readonly valor = input('');
  readonly rotulo = input('Corpo');
  readonly testid = input('html-editor');

  readonly mudou = output<string>();
  readonly focado = output();

  protected readonly erro = signal('');
  private readonly area = viewChild.required<ElementRef<HTMLDivElement>>('area');
  private quill?: Quill;

  /** Resolve quando o editor está pronto (o Quill carrega à parte, fora do pacote inicial). */
  readonly pronto: Promise<void>;
  private avisarPronto!: () => void;

  constructor() {
    this.pronto = new Promise((resolve) => (this.avisarPronto = resolve));
  }

  async ngAfterViewInit(): Promise<void> {
    const { default: QuillClasse } = await import('quill');
    const quill = new QuillClasse(this.area().nativeElement, {
      theme: 'snow',
      modules: {
        toolbar: { container: BARRA, handlers: { image: () => this.escolherImagem() } },
        uploader: {
          mimetypes: ['image/png', 'image/jpeg', 'image/gif', 'image/webp', 'image/bmp'],
          handler: (indice: { index: number }, arquivos: File[]) =>
            void this.inserirArquivos(indice.index, arquivos),
        },
      },
    });
    quill.root.setAttribute('aria-label', this.rotulo());
    quill.root.setAttribute('role', 'textbox');
    quill.root.setAttribute('aria-multiline', 'true');
    if (this.valor()) {
      quill.clipboard.dangerouslyPasteHTML(this.valor(), 'silent');
    }
    quill.on('text-change', () => this.mudou.emit(this.html()));
    quill.root.addEventListener('focus', () => this.focado.emit());
    this.quill = quill;
    this.avisarPronto();
  }

  ngOnDestroy(): void {
    this.quill?.off('text-change');
  }

  /** HTML atual: listas semânticas e espaços comuns (o &nbsp; do Quill quebra a linha mal). */
  html(): string {
    const quill = this.quill;
    if (!quill || quill.getLength() <= 1) {
      return quill?.root.querySelector('img') ? (quill.root.innerHTML ?? '') : '';
    }
    return quill.getSemanticHTML().replace(/&nbsp;/g, ' ');
  }

  /** Insere texto (ex.: um campo "{inicio}") no cursor, ou no fim sem cursor. */
  inserir(texto: string): void {
    const quill = this.quill;
    if (!quill) {
      return;
    }
    const indice = quill.getSelection()?.index ?? quill.getLength() - 1;
    quill.insertText(indice, texto, 'user');
    quill.setSelection(indice + texto.length, 0, 'silent');
  }

  private escolherImagem(): void {
    const campo = document.createElement('input');
    campo.type = 'file';
    campo.accept = 'image/*';
    campo.onchange = () => {
      const indice = this.quill?.getSelection()?.index ?? (this.quill?.getLength() ?? 1) - 1;
      void this.inserirArquivos(indice, Array.from(campo.files ?? []));
    };
    campo.click();
  }

  /** Imagens por arquivo, Ctrl+V ou arrastar: PNG/JPG até 2 MB, outras viram PNG (RN47). */
  async inserirArquivos(indice: number, arquivos: File[]): Promise<void> {
    this.erro.set('');
    for (const arquivo of arquivos) {
      try {
        const url = await logoComoDataUrl(arquivo);
        this.quill?.insertEmbed(indice, 'image', url, 'user');
        indice += 1;
      } catch (e) {
        this.erro.set(e instanceof Error ? e.message : String(e));
      }
    }
  }
}
