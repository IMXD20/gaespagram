import { useMemo, useState } from 'react';
import { CodeBlock } from '../components/CodeBlock';
import { ArrowRightIcon } from '../components/Icons';
import { CODE_EXAMPLES } from '../data/guides';

type ExamplesPageProps = {
  onJumpToMethod: (methodName: string) => void;
};

export function ExamplesPage({ onJumpToMethod }: ExamplesPageProps) {
  const categories = useMemo(
    () => ['All', ...new Set(CODE_EXAMPLES.map((ex) => ex.category))],
    [],
  );
  const [active, setActive] = useState('All');

  const visible = useMemo(
    () =>
      active === 'All'
        ? CODE_EXAMPLES
        : CODE_EXAMPLES.filter((ex) => ex.category === active),
    [active],
  );

  return (
    <div className="page">
      <header className="page-header">
        <div className="eyebrow">Recipes</div>
        <h1>Practical Go examples</h1>
        <p className="page-lead">
          Copyable snippets built against the real <code>telegram</code> and{' '}
          <code>schema</code> packages. Most examples assume an open, authenticated{' '}
          <code>client</code> and return errors directly to the caller.
        </p>
      </header>

      <div className="chip-rail examples-filter" role="tablist" aria-label="Filter examples">
        {categories.map((cat) => {
          const count =
            cat === 'All'
              ? CODE_EXAMPLES.length
              : CODE_EXAMPLES.filter((e) => e.category === cat).length;
          return (
            <button
              key={cat}
              type="button"
              role="tab"
              aria-selected={active === cat}
              className={`chip ${active === cat ? 'active' : ''}`}
              onClick={() => setActive(cat)}
            >
              <span>{cat}</span>
              <span className="chip-count">{count}</span>
            </button>
          );
        })}
      </div>

      <div className="examples-list">
        {visible.map((example) => (
          <article key={example.id} id={example.id} className="example-card">
            <div className="example-card-meta">
              <span className="cat-badge">{example.category}</span>
              {example.imports && (
                <span className="imports-tag">Imports: {example.imports}</span>
              )}
            </div>
            <h2>{example.title}</h2>
            <p className="example-summary">{example.summary}</p>
            {example.note && (
              <div className="callout">
                <p>{example.note}</p>
              </div>
            )}
            <CodeBlock code={example.code} label="Go" />
            {example.sampleOutput && (
              <CodeBlock
                code={example.sampleOutput}
                language="text"
                label="Sample output"
              />
            )}
            {example.relatedMethods.length > 0 && (
              <div className="related-row">
                <span className="related-label">Related methods:</span>
                <div className="related-links">
                  {example.relatedMethods.map((name) => (
                    <button
                      key={name}
                      type="button"
                      className="method-pill-btn"
                      onClick={() => onJumpToMethod(name)}
                    >
                      <code>{name}</code>
                      <ArrowRightIcon size={11} />
                    </button>
                  ))}
                </div>
              </div>
            )}
          </article>
        ))}
      </div>
    </div>
  );
}
