import type { ReactNode } from 'react';

const KEYWORDS = new Set([
  'break',
  'case',
  'chan',
  'const',
  'continue',
  'default',
  'defer',
  'else',
  'fallthrough',
  'for',
  'func',
  'go',
  'goto',
  'if',
  'import',
  'interface',
  'map',
  'package',
  'range',
  'return',
  'select',
  'struct',
  'switch',
  'type',
  'var',
]);

const TYPES = new Set([
  'any',
  'bool',
  'byte',
  'comparable',
  'complex64',
  'complex128',
  'error',
  'float32',
  'float64',
  'int',
  'int8',
  'int16',
  'int32',
  'int64',
  'rune',
  'string',
  'uint',
  'uint8',
  'uint16',
  'uint32',
  'uint64',
  'uintptr',
]);

const LITERALS = new Set(['true', 'false', 'nil', 'iota']);

const TOKEN_RE =
  /(\/\/[^\n]*|\/\*[\s\S]*?\*\/|`[^`]*`|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|\b0[xX][0-9a-fA-F_]+\b|\b\d+(?:\.\d+)?\b|\b[A-Za-z_][A-Za-z0-9_]*\b)/g;

export function highlightGo(code: string): ReactNode[] {
  const nodes: ReactNode[] = [];
  let lastIndex = 0;
  let match: RegExpExecArray | null;
  let key = 0;

  TOKEN_RE.lastIndex = 0;
  while ((match = TOKEN_RE.exec(code)) !== null) {
    if (match.index > lastIndex) {
      nodes.push(code.slice(lastIndex, match.index));
    }

    const token = match[0];
    const nextChar = code[TOKEN_RE.lastIndex];

    if (token.startsWith('//') || token.startsWith('/*')) {
      nodes.push(
        <span key={key++} className="tok-comment">
          {token}
        </span>,
      );
    } else if (
      token.startsWith('"') ||
      token.startsWith('`') ||
      token.startsWith("'")
    ) {
      nodes.push(
        <span key={key++} className="tok-string">
          {token}
        </span>,
      );
    } else if (/^\d/.test(token)) {
      nodes.push(
        <span key={key++} className="tok-number">
          {token}
        </span>,
      );
    } else if (KEYWORDS.has(token)) {
      nodes.push(
        <span key={key++} className="tok-keyword">
          {token}
        </span>,
      );
    } else if (LITERALS.has(token)) {
      nodes.push(
        <span key={key++} className="tok-literal">
          {token}
        </span>,
      );
    } else if (TYPES.has(token)) {
      nodes.push(
        <span key={key++} className="tok-type">
          {token}
        </span>,
      );
    } else if (nextChar === '(') {
      nodes.push(
        <span key={key++} className="tok-func">
          {token}
        </span>,
      );
    } else if (nextChar === '.') {
      nodes.push(
        <span key={key++} className="tok-pkg">
          {token}
        </span>,
      );
    } else if (/^[A-Z]/.test(token)) {
      nodes.push(
        <span key={key++} className="tok-ident-type">
          {token}
        </span>,
      );
    } else {
      nodes.push(token);
    }

    lastIndex = TOKEN_RE.lastIndex;
  }

  if (lastIndex < code.length) {
    nodes.push(code.slice(lastIndex));
  }

  return nodes;
}
