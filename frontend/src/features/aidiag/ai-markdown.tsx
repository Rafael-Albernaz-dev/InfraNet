import { createElement, type ReactNode } from 'react';
import { DataTable } from '../../shared/ui/DataTable';

const inlineToken =
  /(`[^`\n]+`|\*\*[^*\n]+\*\*|__[^_\n]+__|\*[^*\n]+\*|\b_[^_\n]+_\b|!?\[[^\]\n[]{1,512}\]\([^()\n]{1,2048}\))/g;
const heading = /^(#{1,6})\s+(.+)/;
const list = /^\s*([-+*]|\d+[.)])\s+(.+)/;
const fence = /^\s*(```|~~~)/;

function inline(text: string) {
  return text.split(inlineToken).map((part, i) => {
    if (i % 2 === 0) return part;
    if (part.startsWith('`')) return <code key={i}>{part.slice(1, -1)}</code>;
    if (part.startsWith('**') || part.startsWith('__'))
      return <strong key={i}>{part.slice(2, -2)}</strong>;
    if (part.startsWith('[') || part.startsWith('![')) {
      const sep = part.indexOf('](');
      return (
        part.slice(part.indexOf('[') + 1, sep) +
        ' (' +
        part.slice(sep + 2, -1) +
        ')'
      );
    }
    return <em key={i}>{part.slice(1, -1)}</em>;
  });
}

function cells(line: string) {
  return line
    .trim()
    .replace(/^\||\|$/g, '')
    .split('|')
    .map((cell) => cell.trim());
}

function startsTable(lines: string[], i: number) {
  if (!lines[i].includes('|') || !lines[i + 1]?.includes('|')) return false;
  const divider = cells(lines[i + 1]);
  return (
    divider.length === cells(lines[i]).length &&
    divider.every((c) => /^:?-{3,}:?$/.test(c))
  );
}

function table(lines: string[], i: number) {
  const headers = cells(lines[i]);
  const rows: string[][] = [];
  let next = i + 2;
  while (lines[next]?.includes('|') && !fence.test(lines[next]))
    rows.push(cells(lines[next++]));
  const block = (
    <div key={i} className="ai-markdown-table">
      <DataTable plain aria-label="Tabela da resposta">
        <thead>
          <tr>
            {headers.map((h, j) => (
              <th key={j}>{inline(h)}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {rows.map((row, n) => (
            <tr key={n}>
              {row.map((c, j) => (
                <td key={j}>{inline(c)}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </DataTable>
    </div>
  );
  return { block, next };
}

function listBlock(lines: string[], i: number, marker: string) {
  const ordered = /^\d/.test(marker);
  const items: ReactNode[] = [];
  let next = i;
  while (next < lines.length) {
    const match = list.exec(lines[next]);
    if (!match || /^\d/.test(match[1]) !== ordered) break;
    items.push(<li key={next}>{inline(match[2])}</li>);
    next++;
  }
  const block = ordered ? (
    <ol key={i} start={parseInt(marker, 10)}>
      {items}
    </ol>
  ) : (
    <ul key={i}>{items}</ul>
  );
  return { block, next };
}

function paragraph(text: string) {
  const label = /^([\p{L} ][\p{L} 0-9-]{0,23}:)(?=\s)/u.exec(text);
  if (!label) return inline(text);
  return (
    <>
      <b>{label[1]}</b>
      {inline(text.slice(label[1].length))}
    </>
  );
}

function readBlock(lines: string[], i: number) {
  const line = lines[i];
  const code = fence.exec(line);
  if (code) {
    let end = i + 1;
    while (end < lines.length && lines[end].trim() !== code[1]) end++;
    return {
      block: (
        <pre key={i}>
          <code>{lines.slice(i + 1, end).join('\n')}</code>
        </pre>
      ),
      next: end + 1,
    };
  }
  const title = heading.exec(line);
  if (title)
    return {
      block: createElement('h' + title[1].length, { key: i }, inline(title[2])),
      next: i + 1,
    };
  const bullet = list.exec(line);
  if (bullet) return listBlock(lines, i, bullet[1]);
  if (startsTable(lines, i)) return table(lines, i);
  let next = i + 1;
  while (
    lines[next]?.trim() &&
    !heading.test(lines[next]) &&
    !list.test(lines[next]) &&
    !fence.test(lines[next]) &&
    !startsTable(lines, next)
  )
    next++;
  return {
    block: <p key={i}>{paragraph(lines.slice(i, next).join('\n'))}</p>,
    next,
  };
}

export function AIMarkdown({ text }: { text: string }) {
  const lines = text.replace(/\r\n?/g, '\n').split('\n');
  const blocks: ReactNode[] = [];
  for (let i = 0; i < lines.length;) {
    if (!lines[i].trim()) {
      i++;
      continue;
    }
    const { block, next } = readBlock(lines, i);
    blocks.push(block);
    i = next;
  }
  return <div className="ai-markdown">{blocks}</div>;
}
