export type ApiMethod = {
  name: string;
  signature: string;
  description: string;
  category: string;
  example: string;
};

export type PageId =
  | 'overview'
  | 'getting-started'
  | 'reference'
  | 'examples'
  | 'benchmarks';

export type ViewMode = 'cards' | 'index';

export type ThemeMode = 'light' | 'dark';
