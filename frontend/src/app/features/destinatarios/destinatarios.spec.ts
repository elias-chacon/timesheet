import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialog, MatDialogRef } from '@angular/material/dialog';
import { of } from 'rxjs';

import { Cliente, Destinatario, TimesheetApi } from '../../core/timesheet-api';
import { apiFalsa, clientes } from '../../testing/painel-fixture';
import { DadosDestinatario, DestinatarioFormDialogComponent } from './destinatario-form-dialog';
import { DestinatariosFormComponent } from './destinatarios-form';

const abc: Cliente = { id: 1, nome: 'ABC', planilhas: 2 };
const xyz: Cliente = { id: 2, nome: 'XYZ', planilhas: 0 };
const ana: Destinatario = {
  id: 1,
  nome: 'Ana',
  email: 'ana@empresa.com',
  clientes: [
    { clienteId: 1, principal: true },
    { clienteId: 2, principal: false },
  ],
};
const bruno: Destinatario = {
  id: 2,
  nome: 'Bruno',
  email: 'bruno@empresa.com',
  clientes: [{ clienteId: 2, principal: false }],
};
const caio: Destinatario = { id: 3, nome: 'Caio', email: 'caio@empresa.com', clientes: [] };

const botao = (el: HTMLElement, texto: string) =>
  [...el.querySelectorAll('button')].find(
    (b) => b.textContent?.trim() === texto || b.getAttribute('aria-label') === texto,
  )!;

describe('DestinatarioFormDialogComponent', () => {
  async function montar(dados: DadosDestinatario, api = apiFalsa()) {
    const ref = { close: vi.fn() };
    TestBed.configureTestingModule({
      imports: [DestinatarioFormDialogComponent],
      providers: [
        { provide: TimesheetApi, useValue: api },
        { provide: MatDialogRef, useValue: ref },
        { provide: MAT_DIALOG_DATA, useValue: dados },
      ],
    });
    const fixture = TestBed.createComponent(DestinatarioFormDialogComponent);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    const campo = (nome: string) =>
      el.querySelector<HTMLInputElement>(
        `[formcontrolname="${nome}"] input, input[formcontrolname="${nome}"]`,
      )!;
    const preencher = (nome: string, valor: string) => {
      campo(nome).value = valor;
      campo(nome).dispatchEvent(new Event('input'));
    };
    const chips = () =>
      [...el.querySelectorAll('[data-testid="chip-vinculo"]')].map((c) =>
        c.textContent?.replace(/\s+/g, ' ').trim(),
      );
    const componente = fixture.componentInstance as unknown as {
      amarrar(id: number | null): void;
      livres(): Cliente[];
    };
    return { fixture, el, api, ref, campo, preencher, chips, componente };
  }

  it('insere com id 0, amarra clientes pelo combo e marca principal na estrela (RF08, DT-24)', async () => {
    const { fixture, el, api, ref, preencher, chips, componente } = await montar({
      destinatario: null,
      clientes: [abc, xyz],
    });
    expect(el.textContent).toContain('Novo destinatário');
    expect(el.querySelector('[data-testid="sem-clientes"]')).not.toBeNull();
    expect(el.querySelector('[data-testid="amarrar-cliente"]')).not.toBeNull();
    preencher('nome', 'Carla');
    preencher('email', 'carla@empresa.com');

    // O combo amarra; repetido e vazio não fazem nada; o amarrado sai das opções.
    componente.amarrar(2);
    componente.amarrar(2);
    componente.amarrar(null);
    componente.amarrar(1);
    fixture.detectChanges();
    expect(componente.livres()).toEqual([]);
    expect(el.querySelector('[data-testid="amarrar-cliente"]')).toBeNull();
    expect(chips()).toEqual(['☆ XYZ ✕', '☆ ABC ✕']);

    botao(el, 'Principal em ABC').click();
    fixture.detectChanges();
    expect(chips()).toEqual(['☆ XYZ ✕', '★ ABC ✕']);
    expect(botao(el, 'Principal em ABC').getAttribute('aria-pressed')).toBe('true');
    // Botão de verdade para leitores de tela (matChipAvatar trocaria o papel por img).
    expect(botao(el, 'Principal em ABC').getAttribute('role')).toBeNull();
    expect(botao(el, 'Desamarrar XYZ').getAttribute('role')).toBe('button');

    botao(el, 'Desamarrar XYZ').click();
    fixture.detectChanges();
    expect(chips()).toEqual(['★ ABC ✕']);
    expect(componente.livres()).toEqual([xyz]);

    botao(el, 'Salvar').click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());
    expect(api.salvarDestinatario).toHaveBeenCalledWith({
      id: 0,
      nome: 'Carla',
      email: 'carla@empresa.com',
      clientes: [{ clienteId: 1, principal: true }],
    });
    expect(ref.close.mock.calls[0][0]).toMatchObject({ id: 99, nome: 'Carla' });
  });

  it('com um cliente só, o novo já vem amarrado a ele', async () => {
    const { chips, el } = await montar({ destinatario: null, clientes: [abc] });
    expect(chips()).toEqual(['☆ ABC ✕']);
    expect(el.querySelector('[data-testid="amarrar-cliente"]')).toBeNull();
  });

  it('edita mantendo o id e os clientes, sem mexer no original', async () => {
    const { fixture, el, api, ref, campo, chips } = await montar({
      destinatario: ana,
      clientes: [abc, xyz],
    });
    expect(el.textContent).toContain('Editar destinatário');
    expect(campo('email').value).toBe('ana@empresa.com');
    expect(chips()).toEqual(['★ ABC ✕', '☆ XYZ ✕']);
    botao(el, 'Principal em XYZ').click();
    botao(el, 'Principal em XYZ').click();
    fixture.detectChanges();
    botao(el, 'Salvar').click();
    await vi.waitFor(() => expect(ref.close).toHaveBeenCalled());
    expect(api.salvarDestinatario).toHaveBeenCalledWith(ana);
    expect(ana.clientes[1].principal).toBe(false);
  });

  it('nome de cliente que sumiu vira "Cliente N"', async () => {
    const { chips } = await montar({ destinatario: bruno, clientes: [abc] });
    expect(chips()).toEqual(['☆ Cliente 2 ✕']);
  });

  it('campos vazios não chamam o Go', async () => {
    const { fixture, el, api } = await montar({ destinatario: null, clientes: [] });
    botao(el, 'Salvar').click();
    await fixture.whenStable();
    expect(api.salvarDestinatario).not.toHaveBeenCalled();
  });

  it('recusa de e-mail do Go aparece no campo; outra recusa, no alerta', async () => {
    const api = apiFalsa();
    api.salvarDestinatario.mockRejectedValueOnce(new Error('e-mail já cadastrado'));
    const { fixture, el, ref, preencher } = await montar({ destinatario: null, clientes: [] }, api);
    preencher('nome', 'Carla');
    preencher('email', 'ana@empresa.com');
    botao(el, 'Salvar').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('mat-error')?.textContent).toContain('e-mail já cadastrado');
    });
    expect(ref.close).not.toHaveBeenCalled();

    api.salvarDestinatario.mockRejectedValueOnce(new Error('cliente não encontrado'));
    preencher('email', 'carla@empresa.com');
    botao(el, 'Salvar').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('cliente não encontrado');
    });
  });
});

describe('DestinatariosFormComponent', () => {
  async function montar(lista: Destinatario[], respostas: unknown[] = []) {
    const api = apiFalsa();
    api.destinatarios.mockResolvedValue(lista);
    api.clientes.mockResolvedValue(clientes([abc, xyz]));
    const abrir = vi.fn((_componente: unknown, _config?: unknown) => ({
      afterClosed: () => of(respostas.shift()),
    }));
    TestBed.configureTestingModule({
      imports: [DestinatariosFormComponent],
      providers: [{ provide: TimesheetApi, useValue: api }],
    });
    TestBed.overrideProvider(MatDialog, { useValue: { open: abrir } });
    const fixture = TestBed.createComponent(DestinatariosFormComponent);
    fixture.detectChanges();
    await vi.waitFor(() => expect(api.destinatarios).toHaveBeenCalled());
    await fixture.whenStable();
    fixture.detectChanges();
    return { fixture, el: fixture.nativeElement as HTMLElement, api, abrir };
  }

  it('lista nome, e-mail e os clientes em chips com o total (RF07, DT-24)', async () => {
    const { el } = await montar([ana, bruno, caio]);
    const linhas = [...el.querySelectorAll('tr.mat-mdc-row')];
    const chipsDa = (i: number) =>
      [...linhas[i].querySelectorAll('[data-testid="chip-cliente"]')].map((c) =>
        c.textContent?.trim(),
      );
    expect(linhas[0].textContent).toContain('Ana');
    expect(chipsDa(0)).toEqual(['★ ABC', 'XYZ']);
    expect(linhas[1].textContent).toContain('bruno@empresa.com');
    expect(chipsDa(1)).toEqual(['XYZ']);
    expect(linhas[2].textContent).toContain('Nenhum cliente');
    expect(el.textContent).toContain('3 destinatários');
  });

  it('avisa os clientes sem principal (RN07, por cliente)', async () => {
    const { el } = await montar([ana, bruno]);
    expect(el.querySelector('[data-testid="sem-principal"]')?.textContent).toContain(
      'Sem destinatário principal: XYZ',
    );
  });

  it('todos os clientes com principal: sem aviso; um só destinatário no total', async () => {
    const { el } = await montar([
      {
        ...ana,
        clientes: [
          { clienteId: 1, principal: true },
          { clienteId: 2, principal: true },
        ],
      },
    ]);
    expect(el.querySelector('[data-testid="sem-principal"]')).toBeNull();
    expect(el.textContent).toContain('1 destinatário');
  });

  it('lista vazia mostra o estado vazio; inserir abre o formulário com os clientes e recarrega', async () => {
    const { fixture, el, api, abrir } = await montar([], [{ ...ana }]);
    expect(el.textContent).toContain('Nenhum destinatário');
    expect(el.querySelector('[data-testid="sem-principal"]')).toBeNull();
    api.destinatarios.mockResolvedValue([ana]);
    botao(el, 'Inserir novo').click();
    await vi.waitFor(() => expect(api.destinatarios).toHaveBeenCalledTimes(2));
    expect(abrir.mock.calls[0][0]).toBe(DestinatarioFormDialogComponent);
    expect(abrir.mock.calls[0][1]).toMatchObject({
      data: { destinatario: null, clientes: [abc, xyz] },
    });
    fixture.detectChanges();
    expect(el.textContent).toContain('ana@empresa.com');
  });

  it('editar passa a linha; formulário cancelado não recarrega', async () => {
    const { el, api, abrir } = await montar([ana], [undefined]);
    botao(el, 'Editar Ana').click();
    await vi.waitFor(() => expect(abrir).toHaveBeenCalled());
    expect(abrir.mock.calls[0][1]).toMatchObject({ data: { destinatario: ana } });
    expect(api.destinatarios).toHaveBeenCalledTimes(1);
  });

  it('excluir pede confirmação dizendo de quantos clientes sai; confirmado, exclui e recarrega', async () => {
    const { fixture, el, api, abrir } = await montar([ana, bruno, caio], [false, true, true]);
    botao(el, 'Excluir Ana').click();
    await vi.waitFor(() => expect(abrir).toHaveBeenCalledTimes(1));
    expect(abrir.mock.calls[0][1]).toMatchObject({
      data: { mensagem: 'Excluir Ana (ana@empresa.com)? Sai de todos os 2 clientes.' },
    });
    expect(api.excluirDestinatario).not.toHaveBeenCalled();

    botao(el, 'Excluir Bruno').click();
    await vi.waitFor(() => expect(api.excluirDestinatario).toHaveBeenCalledWith(2));
    expect(abrir.mock.calls[1][1]).toMatchObject({
      data: { mensagem: 'Excluir Bruno (bruno@empresa.com)? Sai de 1 cliente.' },
    });
    await vi.waitFor(() => expect(api.destinatarios).toHaveBeenCalledTimes(2));

    botao(el, 'Excluir Caio').click();
    await vi.waitFor(() => expect(api.excluirDestinatario).toHaveBeenCalledWith(3));
    expect(abrir.mock.calls[2][1]).toMatchObject({
      data: { mensagem: 'Excluir Caio (caio@empresa.com)?' },
    });

    api.excluirDestinatario.mockRejectedValueOnce(new Error('registro não encontrado'));
    abrir.mockReturnValueOnce({ afterClosed: () => of(true) });
    botao(el, 'Excluir Ana').click();
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('registro não encontrado');
    });
  });

  it('falha ao carregar aparece no alerta', async () => {
    const api = apiFalsa();
    api.destinatarios.mockRejectedValue(new Error('banco fechado'));
    TestBed.configureTestingModule({
      imports: [DestinatariosFormComponent],
      providers: [{ provide: TimesheetApi, useValue: api }],
    });
    const fixture = TestBed.createComponent(DestinatariosFormComponent);
    fixture.detectChanges();
    const el = fixture.nativeElement as HTMLElement;
    await vi.waitFor(() => {
      fixture.detectChanges();
      expect(el.querySelector('[role="alert"]')?.textContent).toContain('banco fechado');
    });
  });
});
