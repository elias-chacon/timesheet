import { Component, signal, viewChild } from '@angular/core';
import { TestBed } from '@angular/core/testing';

import { TsCellSave, TsColumn, TsDataTableComponent } from './ts-data-table';

interface Item {
  id: number;
  nome: string;
}

@Component({
  imports: [TsDataTableComponent],
  template: `
    <ts-data-table
      [dados]="dados()"
      [colunas]="colunas"
      [chaveLinha]="chave"
      [carregando]="carregando()"
      [tamanhoInicial]="10"
      (rowActivate)="ativada = $event"
      (rowSave)="salvo = $event"
    />
  `,
})
class Hospedeiro {
  readonly tabela = viewChild.required(TsDataTableComponent);
  readonly dados = signal<Item[]>(
    Array.from({ length: 25 }, (_, i) => ({ id: i + 1, nome: `item ${i + 1}` })),
  );
  readonly carregando = signal(false);
  readonly colunas: TsColumn<Item>[] = [
    { chave: 'id', rotulo: 'ID', alinhamento: 'direita' },
    { chave: 'nome', rotulo: 'Nome', editavel: 'texto' },
  ];
  readonly chave = (i: Item) => i.id;
  ativada?: Item;
  salvo?: TsCellSave<Item>;
}

const esperar = (ms: number) => new Promise((r) => setTimeout(r, ms));

async function montar() {
  const fixture = TestBed.createComponent(Hospedeiro);
  await fixture.whenStable();
  fixture.detectChanges();
  return { fixture, host: fixture.componentInstance, el: fixture.nativeElement as HTMLElement };
}

describe('TsDataTableComponent', () => {
  it('pagina e vai para a página do índice pedido', async () => {
    const { fixture, host, el } = await montar();
    expect(el.querySelectorAll('tr.mat-mdc-row').length).toBe(10);

    host.tabela().mostrarIndice(22);
    fixture.detectChanges();
    const linhas = el.querySelectorAll('tr.mat-mdc-row');
    expect(linhas.length).toBe(5);
    expect(linhas[0].textContent).toContain('item 21');
  });

  it('duplo clique ativa a linha sem entrar em edição', async () => {
    const { fixture, host, el } = await montar();
    const celula = el
      .querySelectorAll('tr.mat-mdc-row')[1]
      .querySelectorAll('td')[1] as HTMLElement;
    celula.click();
    celula.dispatchEvent(new MouseEvent('dblclick', { bubbles: true }));
    await esperar(300);
    fixture.detectChanges();

    expect(host.ativada?.id).toBe(2);
    expect(el.querySelector('ts-inline-edit-cell')).toBeNull();
  });

  it('Esc cancela a edição e valor igual não salva', async () => {
    const { fixture, host, el } = await montar();
    const celula = () =>
      el.querySelectorAll('tr.mat-mdc-row')[0].querySelectorAll('td')[1] as HTMLElement;
    celula().click();
    await esperar(300);
    fixture.detectChanges();
    el.querySelector('ts-inline-edit-cell input')!.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Escape' }),
    );
    fixture.detectChanges();
    expect(el.querySelector('ts-inline-edit-cell')).toBeNull();

    celula().click();
    await esperar(300);
    fixture.detectChanges();
    el.querySelector('ts-inline-edit-cell input')!.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'Enter' }),
    );
    fixture.detectChanges();
    expect(host.salvo).toBeUndefined();
  });

  it('Enter na linha ativa e coluna não editável não abre edição', async () => {
    const { fixture, host, el } = await montar();
    const linha = el.querySelectorAll('tr.mat-mdc-row')[2] as HTMLElement;
    (linha.querySelector('td') as HTMLElement).click();
    linha.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter' }));
    await esperar(300);
    fixture.detectChanges();
    expect(host.ativada?.id).toBe(3);
    expect(el.querySelector('ts-inline-edit-cell')).toBeNull();
  });

  it('mostra esqueleto ao carregar e texto sem dados', async () => {
    const { fixture, host, el } = await montar();
    host.carregando.set(true);
    fixture.detectChanges();
    expect(el.querySelector('[aria-busy="true"]')).not.toBeNull();

    host.carregando.set(false);
    host.dados.set([]);
    fixture.detectChanges();
    expect(el.textContent).toContain('Nada para mostrar.');
  });
});
