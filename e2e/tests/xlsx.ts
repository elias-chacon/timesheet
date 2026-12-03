import { readFileSync } from 'node:fs';
import { inflateRawSync } from 'node:zlib';

/**
 * Lê as partes de um xlsx (zip) sem dependência extra: diretório central +
 * deflate/stored, o que o excelize grava.
 */
export function partesDoXlsx(caminho: string): Map<string, string> {
  const zip = readFileSync(caminho);
  const fim = zip.lastIndexOf(Buffer.from([0x50, 0x4b, 0x05, 0x06]));
  if (fim < 0) {
    throw new Error(`${caminho} não é um zip`);
  }
  const total = zip.readUInt16LE(fim + 10);
  let pos = zip.readUInt32LE(fim + 16);
  const partes = new Map<string, string>();
  for (let i = 0; i < total; i++) {
    const metodo = zip.readUInt16LE(pos + 10);
    const tamanho = zip.readUInt32LE(pos + 20);
    const nomeLen = zip.readUInt16LE(pos + 28);
    const extraLen = zip.readUInt16LE(pos + 30);
    const comentarioLen = zip.readUInt16LE(pos + 32);
    const local = zip.readUInt32LE(pos + 42);
    const nome = zip.subarray(pos + 46, pos + 46 + nomeLen).toString('utf8');
    const inicio = local + 30 + zip.readUInt16LE(local + 26) + zip.readUInt16LE(local + 28);
    const dados = zip.subarray(inicio, inicio + tamanho);
    partes.set(nome, (metodo === 8 ? inflateRawSync(dados) : dados).toString('utf8'));
    pos += 46 + nomeLen + extraLen + comentarioLen;
  }
  return partes;
}
