import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialog, MatDialogRef } from '@angular/material/dialog';
import { of } from 'rxjs';

import { ModeloEmail, TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa, clientes, modeloPadrao } from '../../testing/painel-fixture';
import { TsHtmlEditorComponent } from '../../shared/ui/ts-html-editor';
import { DadosModeloEmail, ModeloEmailFormDialogComponent } from './modelo-email-form-dialog';
import { ModelosEmailFormComponent } from './modelos-email-form';
import { textoDoToast } from '../../testing/toast';

type Api = ReturnType<typeof apiFalsa>;

// O Quill carrega sob demanda e a prévia espera 300 ms: na suíte inteira, 5 s não bastam.
vi.setConfig({ testTimeout: 15_000 });

const PNG_1X1 =
  'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==';

async function montarFormulario(dados: Partial<DadosModeloEmail> = {}, api: Api = apiFalsa()) {
  const ref = { close: vi.fn() };
  TestBed.configureTestingModule({
    imports: [ModeloEmailFormDialogComponent],
    providers: [
      { provide: TimesheetApi, useValue: api },
      { provide: MatDialogRef, useValue: ref },
      {
        provide: MAT_DIALOG_DATA,
        useValue: {
          modelo: null,
          clientes: clientes().clientes,
          modelos: [modeloPadrao()],
          ...dados,
        },
      },
    ],
  });
  const fixture = TestBed.createComponent(ModeloEmailFormDialogComponent);
  fixture.detectChanges();
  const editor = fixture.debugElement.query(
    (d) => d.componentInstance instanceof TsHtmlEditorComponent,
  ).componentInstance as TsHtmlEditorComponent;
  await editor.pronto;
  fixture.detectChanges();
  const el = fixture.nativeElement as HTMLElement;
  const sel = <T extends Element = HTMLElement>(css: string) => el.querySelector<T>(css);
  const digitar = (css: string, valor: string) => {
    const campo = sel<HTMLInputElement>(css)!;
    campo.value = valor;
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();
  };
  const salvar = () =>
    [...el.querySelectorAll('button')].find((b) => b.textContent?.trim() === 'Salvar')!;
  return { fixture, el, api, ref, editor, sel, digitar, salvar };
}

describe('ModeloEmailFormDialogComponent', () => {
  it('novo: assunto sugerido, campos no corpo pelo editor, prévia do Go e grava com os clientes (RF35, RN45)', async () => {
    const { fixture, el, api, ref, editor, sel, digitar, salvar } = await montarFormulario();
    expect(sel<HTMLInputElement>('[formcontrolname="assunto"]')!.value).toBe(
      'Timesheet {inicio} a {fim}',
    );
    digitar('[formcontrolname="nome"]', 'Cliente XYZ');
    sel<HTMLButtonElement>('[data-testid="campo-nome-arquivo"]')!.click();
    await vi.waitFor(() => expect(editor.html()).toContain('{nome-arquivo}'));
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(sel('[data-testid="previa-email"]')?.textContent).toContain('{nome-arquivo}');
    });
    expect(api.previaEmail).toHaveBeenLastCalledWith(
      'Timesheet {inicio} a {fim}',
      expect.stringContaining('{nome-arquivo}'),
    );

    // Combo mostra de qual modelo o cliente vem; amarrado, o chip avisa que sai de lá.
    expect(el.textContent).not.toContain('sai de');
    (fixture.componentInstance as unknown as { amarrar(id: number): void }).amarrar(1);
    fixture.detectChanges();
    expect(sel('[data-testid="chip-modelo"]')?.textContent).toContain('sai de Padrão');

    salvar().click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());
    expect(api.salvarModeloEmail).toHaveBeenCalledWith(
      expect.objectContaining({
        id: 0,
        nome: 'Cliente XYZ',
        assunto: 'Timesheet {inicio} a {fim}',
        clientes: [1],
        corpo: expect.stringContaining('{nome-arquivo}'),
      }),
    );
  });

  it('campo no assunto vai na posição do cursor; desamarrar tira o chip', async () => {
    const modelo: ModeloEmail = { ...modeloPadrao(), assunto: 'TS ' };
    const { fixture, sel } = await montarFormulario({ modelo });
    const assunto = sel<HTMLInputElement>('[formcontrolname="assunto"]')!;
    assunto.dispatchEvent(new Event('focus'));
    assunto.setSelectionRange(3, 3);
    fixture.detectChanges();
    expect(sel('.campos .rotulo')?.textContent).toContain('no assunto');
    sel<HTMLButtonElement>('[data-testid="campo-fim"]')!.click();
    expect(assunto.value).toBe('TS {fim}');

    expect(sel('[data-testid="chip-modelo"]')?.textContent).not.toContain('sai de');
    sel<HTMLButtonElement>('[aria-label="Desamarrar Cliente 1"]')!.click();
    fixture.detectChanges();
    expect(sel('[data-testid="sem-clientes-modelo"]')).not.toBeNull();
  });

  it('recusa do Go aparece; prévia com campo ruim mostra o motivo; nome vazio não chama o Go', async () => {
    const api = apiFalsa();
    api.previaEmail.mockRejectedValue(new Error('assunto: campo desconhecido {x}'));
    api.salvarModeloEmail.mockRejectedValueOnce(
      new Error('já existe um modelo de e-mail com esse nome'),
    );
    const { fixture, el, digitar, salvar } = await montarFormulario({}, api);
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('.erro-previa')?.textContent).toContain('campo desconhecido');
    });
    salvar().click();
    await fixture.whenStable();
    expect(api.salvarModeloEmail).not.toHaveBeenCalled();
    digitar('[formcontrolname="nome"]', 'Padrão');
    salvar().click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(textoDoToast()).toContain('já existe');
    });
  });

  it('editor: imagem PNG entra como data URL; arquivo que não é imagem dá erro (RN47)', async () => {
    const modelo: ModeloEmail = { ...modeloPadrao(), corpo: '<p>Oi</p>' };
    const { fixture, editor, el } = await montarFormulario({ modelo });
    expect(editor.html()).toContain('Oi');
    const png = await (await fetch(PNG_1X1)).blob();
    await editor.inserirArquivos(0, [new File([png], 'a.png', { type: 'image/png' })]);
    expect(editor.html()).toContain('data:image/png;base64,');
    await editor.inserirArquivos(0, [new File(['x'], 'a.txt', { type: 'text/plain' })]);
    fixture.detectChanges();
    expect(el.querySelector('.ts-html-editor-erro')?.textContent).toContain('não é uma imagem');
  });
  it('editor: imagem de endereço externo sai com aviso; PNG embutido fica (RN47)', async () => {
    const modelo: ModeloEmail = {
      ...modeloPadrao(),
      corpo: `<p>Oi</p><p><img src="${PNG_1X1}"><img src="https://exemplo.test/assinatura.svg"></p>`,
    };
    const { fixture, editor, el } = await montarFormulario({ modelo });
    expect(editor.html()).toContain('https://exemplo.test');
    await editor.normalizarImagens();
    fixture.detectChanges();
    expect(editor.html()).not.toContain('https://exemplo.test');
    expect(editor.html()).toContain('data:image/png;base64,');
    expect(el.querySelector('.ts-html-editor-erro')?.textContent).toContain(
      'Imagem de endereço externo removida',
    );
    // Nada fora do formato: não mexe nem avisa.
    await editor.normalizarImagens();
    expect(editor.html()).toContain('data:image/png;base64,');
  });
});

async function montarLista(api: Api = apiFalsa(), confirma = true) {
  const abrir = vi.fn().mockReturnValue({ afterClosed: () => of(confirma) });
  TestBed.configureTestingModule({
    imports: [ModelosEmailFormComponent],
    providers: [{ provide: TimesheetApi, useValue: api }],
  });
  TestBed.overrideProvider(MatDialog, { useValue: { open: abrir } });
  const fixture = TestBed.createComponent(ModelosEmailFormComponent);
  const el = fixture.nativeElement as HTMLElement;
  // A lista carrega em duas chamadas ao Go: espera as linhas (ou o erro) aparecerem.
  await vi.waitFor(() => {
    fixture.detectChanges();
    expect(el.querySelector('[aria-label^="Excluir"], [role="alert"]')).not.toBeNull();
  });
  const botao = (rotulo: string) =>
    [...el.querySelectorAll<HTMLButtonElement>('button')].find(
      (b) => b.getAttribute('aria-label') === rotulo || b.textContent?.trim() === rotulo,
    )!;
  return { fixture, el, api, abrir, botao };
}

describe('ModelosEmailFormComponent', () => {
  it('lista com os clientes em chips; cliente sem modelo vira aviso (RN46)', async () => {
    const api = apiFalsa();
    api.clientes.mockResolvedValue(
      clientes([
        { id: 1, nome: 'Cliente 1', planilhas: 2 },
        { id: 2, nome: 'XYZ', planilhas: 0 },
      ]),
    );
    const { el } = await montarLista(api);
    expect(el.querySelector('[data-testid="chip-cliente-modelo"]')?.textContent).toContain(
      'Cliente 1',
    );
    expect(el.querySelector('[data-testid="sem-modelo"]')?.textContent).toContain(
      'Sem modelo: XYZ',
    );
    expect(el.textContent).toContain('1 modelo');
  });

  it('novo e editar abrem o formulário com os modelos; salvo recarrega', async () => {
    const { botao, abrir, api } = await montarLista();
    botao('Novo modelo').click();
    expect(abrir).toHaveBeenCalledWith(
      ModeloEmailFormDialogComponent,
      expect.objectContaining({
        data: expect.objectContaining({ modelo: null, modelos: [modeloPadrao()] }),
      }),
    );
    await vi.waitFor(() => expect(api.modelosEmail).toHaveBeenCalledTimes(2));
    botao('Editar Padrão').click();
    expect(abrir).toHaveBeenLastCalledWith(
      ModeloEmailFormDialogComponent,
      expect.objectContaining({ data: expect.objectContaining({ modelo: modeloPadrao() }) }),
    );
  });

  it('excluir confirma dizendo quem fica sem modelo; cancelar não exclui; erro aparece', async () => {
    const { botao, abrir, api, fixture, el } = await montarLista();
    botao('Excluir Padrão').click();
    await vi.waitFor(() => expect(api.excluirModeloEmail).toHaveBeenCalledWith(1));
    expect(abrir.mock.calls[0][1].data.mensagem).toContain('Cliente 1 fica sem modelo');

    TestBed.resetTestingModule();
    const outra = await montarLista(apiFalsa(), false);
    outra.botao('Excluir Padrão').click();
    await outra.fixture.whenStable();
    expect(outra.api.excluirModeloEmail).not.toHaveBeenCalled();

    TestBed.resetTestingModule();
    const ruim = apiFalsa();
    ruim.modelosEmail.mockRejectedValue(new Error('banco fechado'));
    const falha = await montarLista(ruim);
    await vi.waitFor(() => {
      falha.fixture.detectChanges();
      expect(falha.el.querySelector('[role="alert"]')?.textContent).toContain('banco fechado');
    });
    expect(fixture && el).toBeTruthy();
  });
});
