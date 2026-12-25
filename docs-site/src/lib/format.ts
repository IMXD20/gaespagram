export function formatDescription(text: string): string {
  const trimmed = text.trim();
  if (!trimmed) return '';
  return trimmed.charAt(0).toUpperCase() + trimmed.slice(1);
}

export function slugifyCategory(category: string): string {
  return category
    .toLowerCase()
    .replace(/&/g, 'and')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '');
}

export function extractReturnSummary(signature: string): string {
  const parenEnd = signature.lastIndexOf(')');
  if (parenEnd === -1) return '';
  // Look for the parameter list close by matching parens from the first '('
  const openIdx = signature.indexOf('(');
  if (openIdx === -1) return '';
  let depth = 0;
  let closeIdx = -1;
  for (let i = openIdx; i < signature.length; i++) {
    if (signature[i] === '(') depth++;
    else if (signature[i] === ')') {
      depth--;
      if (depth === 0) {
        closeIdx = i;
        break;
      }
    }
  }
  if (closeIdx === -1) return '';
  return signature.slice(closeIdx + 1).trim();
}
