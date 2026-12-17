import { TestBed } from '@angular/core/testing';
import { MatDialog } from '@angular/material/dialog';
import { MatSelect } from '@angular/material/select';
import { By } from '@angular/platform-browser';
import { of } from 'rxjs';

import { TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa, clientes } from '../../testing/painel-fixture';
import { ClientSelectComponent } from './client-select';
import { ClienteStore } from './cliente-store';
import { ClientesDialogComponent } from './clientes-dialog';
import { textoDoToast } from '../../testing/toast';

const dois = () =>
  clientes([
    { id: 1, nome: 'ABC', planilhas: 3 },
    { id: 2, nome: 'XYZ', planilhas: 1 },
  ]);

const botao = (el: HTMLElement, texto: string) =>
  [...el.querySelectorAll('button')].find(
    (b) => b.textContent?.trim() === texto || b.getAttribute('aria-label') === texto,
  )!;

describe('ClienteStore', () => {
  it('troca o cliente e recarrega o dashboard; o mesmo cliente não faz nada (RF21)', async () => {
    const api = apiFalsa();
    api.clientes.mockResolvedValue(dois());
    TestBed.configureTestingModule({ providers: [{ provide: TimesheetApi, useValue: api }] });
    const store = TestBed.inject(ClienteStore);
    await store.carregar();
    expect(store.varios()).toBe(true);
    expect(store.nomeSelecionado()).toBe('ABC');

    await store.selecionar(1);
    expect(api.selecionarCliente).not.toHaveBeenCalled();

    api.selecionarCliente.mockResolvedValue({ ...dois(), selecionado: 2 });
    await store.selecionar(2);
    expect(api.selecionarCliente).toHaveBeenCalledWith(2);
    expect(store.nomeSelecionado()).toBe('XYZ');
    expect(api.planilhas).toHaveBeenCalled();
  });

  it('recarrega o dashboard só quando a exclusão troca o selecionado', async () => {
    const api = apiFalsa();
    api.clientes.mockResolvedValue(dois());
    TestBed.configureTestingModule({ providers: [{ provide: TimesheetApi, useValue: api }] });
    const store = TestBed.inject(ClienteStore);
    await store.carregar();

    await store.atualizado(clientes([{ id: 1, nome: 'ABC', planilhas: 3 }]));
    expect(api.planilhas).not.toHaveBeenCalled();
    expect(store.varios()).toBe(false);

    await store.atualizado(clientes([{ id: 2, nome: 'XYZ', planilhas: 1 }]));
    expect(api.planilhas).toHaveBeenCalled();
  });
});

describe('ClientesDialogComponent', () => {
  async function montar(api = apiFalsa(), confirma = true) {
    const dialog = { open: vi.fn().mockReturnValue({ afterClosed: () => of(confirma) }) };
    TestBed.configureTestingModule({
      imports: [ClientesDialogComponent],
      providers: [{ provide: TimesheetApi, useValue: api }],
    });
    // MatDialogModule do componente traz o próprio MatDialog: só o override o troca.
    TestBed.overrideProvider(MatDialog, { useValue: dialog });
    const fixture = TestBed.createComponent(ClientesDialogComponent);
    await fixture.whenStable();
    fixture.detectChanges();
    return { fixture, api, dialog, el: fixture.nativeElement as HTMLElement };
  }

  it('lista com a contagem de planilhas e o selecionado', async () => {
    const api = apiFalsa();
    api.clientes.mockResolvedValue(dois());
    const { el } = await montar(api);
    expect(el.querySelector('[data-testid="cliente-ABC"]')?.textContent).toContain('3 planilhas');
    expect(el.querySelector('[data-testid="cliente-ABC"]')?.textContent).toContain('Selecionado');
    expect(el.querySelector('[data-testid="cliente-XYZ"]')?.textContent).toContain('1 planilha');
    expect(botao(el, 'Selecionar')).toBeTruthy();
  });

  it('inclui copiando o padrão e já seleciona o novo (RN27)', async () => {
    const { fixture, api, el } = await montar();
    const campo = el.querySelector<HTMLInputElement>('[data-testid="novo-cliente"]')!;
    campo.value = '  DEF ';
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    botao(el, 'Incluir').click();
    await vi.waitFor(() => expect(api.selecionarCliente).toHaveBeenCalledWith(2));
    expect(api.criarCliente).toHaveBeenCalledWith('DEF', true);
    fixture.detectChanges();
    expect(textoDoToast()).toContain('DEF incluído e selecionado');
  });

  it('inclui em branco quando desmarca a cópia', async () => {
    const { fixture, api, el } = await montar();
    el.querySelector<HTMLElement>('mat-checkbox input')!.click();
    const campo = el.querySelector<HTMLInputElement>('[data-testid="novo-cliente"]')!;
    campo.value = 'DEF';
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    botao(el, 'Incluir').click();
    await vi.waitFor(() => expect(api.criarCliente).toHaveBeenCalledWith('DEF', false));
  });

  it('mostra o erro do Go (nome repetido) sem fechar', async () => {
    const api = apiFalsa();
    api.criarCliente.mockRejectedValue(new Error('já existe um cliente com esse nome'));
    const { fixture, el } = await montar(api);
    const campo = el.querySelector<HTMLInputElement>('[data-testid="novo-cliente"]')!;
    campo.value = 'Cliente 1';
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    botao(el, 'Incluir').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(textoDoToast()).toContain('já existe');
    });
  });

  it('renomeia e recarrega a lista', async () => {
    const { fixture, api, el } = await montar();
    botao(el, 'Renomear Cliente 1').click();
    fixture.detectChanges();
    await fixture.whenStable();
    const campo = el.querySelector<HTMLInputElement>('.renomear input')!;
    campo.value = 'ABC';
    campo.dispatchEvent(new Event('input'));
    fixture.detectChanges();
    botao(el, 'Salvar').click();
    await vi.waitFor(() => expect(api.renomearCliente).toHaveBeenCalledWith(1, 'ABC'));
    expect(api.clientes).toHaveBeenCalledTimes(2);
  });

  it('não deixa excluir o último cliente', async () => {
    const { el } = await montar();
    expect(botao(el, 'Excluir Cliente 1').disabled).toBe(true);
  });

  it('exclui depois de confirmar, dizendo quantas planilhas vão junto', async () => {
    const api = apiFalsa();
    api.clientes.mockResolvedValue(dois());
    api.excluirCliente.mockResolvedValue(clientes([{ id: 1, nome: 'ABC', planilhas: 3 }]));
    const { fixture, dialog, el } = await montar(api);
    botao(el, 'Excluir XYZ').click();
    await vi.waitFor(() => expect(api.excluirCliente).toHaveBeenCalledWith(2));
    expect(dialog.open.mock.calls[0][1].data.mensagem).toContain('1 planilha com todos');
    fixture.detectChanges();
    expect(textoDoToast()).toContain('XYZ excluído');
    expect(el.querySelector('[data-testid="cliente-XYZ"]')).toBeNull();
  });

  it('cancelar a confirmação não exclui', async () => {
    const api = apiFalsa();
    api.clientes.mockResolvedValue(dois());
    const { el } = await montar(api, false);
    botao(el, 'Excluir XYZ').click();
    await new Promise((r) => setTimeout(r, 0));
    expect(api.excluirCliente).not.toHaveBeenCalled();
  });
});

describe('ClientSelectComponent', () => {
  it('"Gerenciar clientes…" abre o diálogo e volta ao cliente selecionado', () => {
    const fixture = TestBed.createComponent(ClientSelectComponent);
    fixture.componentRef.setInput('clientes', dois().clientes);
    fixture.componentRef.setInput('selecionado', 1);
    fixture.detectChanges();
    const comp = fixture.componentInstance as unknown as {
      escolher(v: number): void;
      selecionar: { subscribe(f: (v: number) => void): void };
      gerenciarClientes: { subscribe(f: () => void): void };
    };
    const escolhidos: number[] = [];
    let gerenciou = 0;
    comp.selecionar.subscribe((v) => escolhidos.push(v));
    comp.gerenciarClientes.subscribe(() => gerenciou++);

    comp.escolher(0);
    fixture.detectChanges();
    expect(gerenciou).toBe(1);
    expect(escolhidos).toEqual([]);
    expect(fixture.debugElement.query(By.directive(MatSelect)).componentInstance.value).toBe(1);

    comp.escolher(2);
    expect(escolhidos).toEqual([2]);
  });
});
