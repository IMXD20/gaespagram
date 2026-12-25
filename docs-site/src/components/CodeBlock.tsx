import { useEffect, useMemo, useState } from 'react';
import { copyText } from '../lib/clipboard';
import { highlightGo } from '../lib/goHighlight';
import { CheckIcon, CopyIcon } from './Icons';

type CodeBlockProps = {
  code: string;
  language?: 'go' | 'sh' | 'text';
  label?: string;
  variant?: 'default' | 'signature';
  className?: string;
};

export function CodeBlock({
  code,
  language = 'go',
  label,
  variant = 'default',
  className = '',
}: CodeBlockProps) {
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    if (!copied) return;
    const timer = window.setTimeout(() => setCopied(false), 1800);
    return () => window.clearTimeout(timer);
  }, [copied]);

  const highlighted = useMemo(
    () => (language === 'go' ? highlightGo(code) : code),
    [code, language],
  );

  const handleCopy = async () => {
    const ok = await copyText(code);
    if (ok) setCopied(true);
  };

  if (variant === 'signature') {
    return (
      <div className={`sig-block ${className}`}>
        <div className="sig-head">
          {label && <span className="sig-label">{label}</span>}
          <button
            type="button"
            className={`copy-btn sig-copy ${copied ? 'copied' : ''}`}
            onClick={handleCopy}
            aria-label={copied ? 'Signature copied' : `Copy ${label ?? 'signature'}`}
          >
            {copied ? <CheckIcon size={12} /> : <CopyIcon size={12} />}
            <span>{copied ? 'Copied' : 'Copy'}</span>
          </button>
        </div>
        <pre className="sig-pre">
          <code>{highlighted}</code>
        </pre>
      </div>
    );
  }

  return (
    <div className={`code-block ${className}`}>
      <div className="code-head">
        <span className="code-lang">{label ?? (language === 'sh' ? 'Shell' : 'Go')}</span>
        <button
          type="button"
          className={`copy-btn ${copied ? 'copied' : ''}`}
          onClick={handleCopy}
          aria-label={copied ? 'Code copied' : `Copy ${label ?? language} snippet`}
        >
          {copied ? <CheckIcon size={13} /> : <CopyIcon size={13} />}
          <span>{copied ? 'Copied' : 'Copy'}</span>
        </button>
      </div>
      <pre className="code-pre">
        <code>{highlighted}</code>
      </pre>
    </div>
  );
}
