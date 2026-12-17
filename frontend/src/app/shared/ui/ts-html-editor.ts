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

import { blobDaUrl, logoComoDataUrl } from '../imagem';

/** O que o e-mail leva como está (domain.mimeDaImagem); o resto vira PNG. */
const IMAGEM_DO_EMAIL = /^data:image\/(png|jpeg);base64,/;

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
  private quillClasse?: typeof Quill;
  private normalizando: Promise<void> = Promise.resolve();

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
          mimetypes: [
            'image/png',
            'image/jpeg',
            'image/gif',
            'image/webp',
            'image/bmp',
            'image/svg+xml',
          ],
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
    quill.on('text-change', (_delta, _antes, origem) => {
      this.mudou.emit(this.html());
      // Colar ou arrastar HTML traz <img> de qualquer tipo (SVG de assinatura,
      // link externo): converte já, para não sumir ao salvar (RN47).
      if (origem === 'user') {
        void this.normalizarImagens();
      }
    });
    quill.root.addEventListener('focus', () => this.focado.emit());
    this.quill = quill;
    this.quillClasse = QuillClasse;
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

  /**
   * Deixa toda imagem do corpo como o e-mail leva: PNG ou JPG embutido (RN47).
   * SVG, GIF, WebP e blob: viram PNG; link externo (http, cid…) sai, com aviso,
   * pois o e-mail não busca imagem fora. O formulário espera isto antes de salvar.
   */
  normalizarImagens(): Promise<void> {
    this.normalizando = this.normalizando.then(() => this.converterImagens());
    return this.normalizando;
  }

  private async converterImagens(): Promise<void> {
    const quill = this.quill;
    const Classe = this.quillClasse;
    if (!quill || !Classe) {
      return;
    }
    const fora = Array.from(quill.root.querySelectorAll('img')).filter(
      (img) => !IMAGEM_DO_EMAIL.test(img.getAttribute('src') ?? ''),
    );
    if (fora.length === 0) {
      return;
    }
    let externas = 0;
    let falha = '';
    for (const img of fora) {
      const blot = Classe.find(img);
      if (!blot || blot instanceof Classe) {
        continue;
      }
      const indice = quill.getIndex(blot);
      const src = img.getAttribute('src') ?? '';
      const largura = img.getAttribute('width');
      let url = '';
      if (/^(data|blob):/i.test(src)) {
        try {
          url = await logoComoDataUrl(await blobDaUrl(src));
        } catch (e) {
          falha = e instanceof Error ? e.message : String(e);
        }
      } else {
        externas += 1;
      }
      quill.deleteText(indice, 1, 'silent');
      if (url) {
        quill.insertEmbed(indice, 'image', url, 'silent');
        if (largura) {
          quill.formatText(indice, 1, { width: largura }, 'silent');
        }
      }
    }
    if (externas > 0) {
      falha =
        externas === 1
          ? 'Imagem de endereço externo removida: o e-mail não busca imagem fora. Insira o arquivo pelo botão de imagem.'
          : `${externas} imagens de endereço externo removidas: o e-mail não busca imagem fora. Insira os arquivos pelo botão de imagem.`;
    }
    this.erro.set(falha);
    this.mudou.emit(this.html());
  }
}
