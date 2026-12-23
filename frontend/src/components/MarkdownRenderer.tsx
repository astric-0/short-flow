import { useEffect, useState, type ReactNode } from 'react';
import { Check, Copy } from 'lucide-react';

interface MarkdownRendererProps {
  content: string;
  compact?: boolean;
  frontmatterTitle?: string;
  onOpenExternalUrl?: (url: string) => void;
}

/** Returns true when a filename or MIME type represents a Markdown document. */
export function isMarkdownFile(fileName?: string, mimeType?: string): boolean {
  const fn = (fileName || '').trim().toLowerCase();
  const mt = (mimeType || '').trim().toLowerCase();
  return (
    fn.endsWith('.md') ||
    fn.endsWith('.markdown') ||
    fn.endsWith('.mdx') ||
    mt.includes('markdown')
  );
}

interface FrontmatterData {
  entries: Array<{ key: string; value: string }>;
  body: string;
}

function splitFrontmatter(raw: string): FrontmatterData {
  const norm = (raw || '').replace(/\r\n/g, '\n');
  if (!norm.startsWith('---\n')) {
    return { entries: [], body: norm };
  }
  const endIdx = norm.indexOf('\n---', 4);
  if (endIdx < 0) {
    return { entries: [], body: norm };
  }
  const header = norm.slice(4, endIdx);
  const body = norm.slice(endIdx + 4).replace(/^\n+/, '');
  const entries: Array<{ key: string; value: string }> = [];
  const lines = header.split('\n');
  for (let i = 0; i < lines.length; i++) {
    const line = lines[i];
    const m = line.match(/^([A-Za-z0-9_-]+):\s*(.*)$/);
    if (!m) continue;
    const key = m[1];
    let val = m[2].trim();
    if (val === '>-' || val === '|-' || val === '|' || val === '>') {
      const folded: string[] = [];
      while (i + 1 < lines.length && /^\s+/.test(lines[i + 1])) {
        i++;
        folded.push(lines[i].trim());
      }
      val = folded.join(' ');
    } else {
      val = val.replace(/^['"]|['"]$/g, '');
    }
    if (val) entries.push({ key, value: val });
  }
  return { entries, body };
}

function renderInline(
  text: string,
  onOpenExternalUrl?: (url: string) => void
): ReactNode[] {
  const nodes: ReactNode[] = [];
  const pattern = /(`[^`]+`|\*\*[^*]+\*\*|~~[^~]+~~|\*[^*\n]+\*|\[[^\]]+\]\([^)]+\))/g;
  let lastIdx = 0;
  let match: RegExpExecArray | null;
  let keyCounter = 0;

  while ((match = pattern.exec(text)) !== null) {
    if (match.index > lastIdx) {
      nodes.push(text.slice(lastIdx, match.index));
    }
    const token = match[0];
    const k = `in-${keyCounter++}`;
    if (token.startsWith('`') && token.endsWith('`')) {
      nodes.push(
        <code
          key={k}
          className="px-1.5 py-0.5 rounded text-[0.9em] font-mono border"
          style={{ background: 'rgba(255,255,255,0.06)', borderColor: 'var(--border-main)' }}
        >
          {token.slice(1, -1)}
        </code>
      );
    } else if (token.startsWith('**') && token.endsWith('**')) {
      nodes.push(
        <strong key={k} className="font-semibold" style={{ color: 'var(--text-main)' }}>
          {renderInline(token.slice(2, -2), onOpenExternalUrl)}
        </strong>
      );
    } else if (token.startsWith('~~') && token.endsWith('~~')) {
      nodes.push(
        <del key={k} className="line-through opacity-70">
          {renderInline(token.slice(2, -2), onOpenExternalUrl)}
        </del>
      );
    } else if (token.startsWith('*') && token.endsWith('*')) {
      nodes.push(
        <em key={k} className="italic opacity-95">
          {renderInline(token.slice(1, -1), onOpenExternalUrl)}
        </em>
      );
    } else if (token.startsWith('[')) {
      const lm = token.match(/^\[([^\]]+)\]\(([^)]+)\)$/);
      if (lm) {
        const [, label, href] = lm;
        const isHttp = /^https?:\/\//i.test(href);
        nodes.push(
          isHttp && onOpenExternalUrl ? (
            <button
              key={k}
              type="button"
              onClick={() => onOpenExternalUrl(href)}
              className="underline decoration-sky-400/60 text-sky-300 hover:text-sky-200 cursor-pointer"
              title={href}
            >
              {label}
            </button>
          ) : (
            <span key={k} className="underline decoration-sky-400/40 text-sky-300" title={href}>
              {label}
            </span>
          )
        );
      } else {
        nodes.push(token);
      }
    }
    lastIdx = match.index + token.length;
  }

  if (lastIdx < text.length) {
    nodes.push(text.slice(lastIdx));
  }
  return nodes;
}

function CodeBlock({ lang, code }: { lang: string; code: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div
      className="my-2.5 rounded-xl border overflow-hidden"
      style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
    >
      <div
        className="px-3 py-1 border-b flex items-center justify-between text-[10px]"
        style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)', color: 'var(--text-muted)' }}
      >
        <span className="font-mono uppercase tracking-wider">{lang || 'code'}</span>
        <button
          type="button"
          onClick={() => {
            navigator.clipboard?.writeText(code);
            setCopied(true);
            setTimeout(() => setCopied(false), 1500);
          }}
          className="inline-flex items-center gap-1 hover:opacity-100 opacity-75 cursor-pointer"
        >
          {copied ? <Check size={10} className="text-emerald-400" /> : <Copy size={10} />}
          <span>{copied ? 'Copied' : 'Copy'}</span>
        </button>
      </div>
      <pre className="p-3 overflow-x-auto text-[11px] font-mono leading-relaxed whitespace-pre">
        {code}
      </pre>
    </div>
  );
}

function parseTableRow(line: string): string[] {
  return line
    .trim()
    .replace(/^\|/, '')
    .replace(/\|$/, '')
    .split('|')
    .map((c) => c.trim());
}

function isSeparatorRow(line: string): boolean {
  return /^\s*\|?(\s*:?-{2,}:?\s*\|)+\s*:?-{2,}:?\s*\|?\s*$/.test(line);
}

export function MarkdownRenderer({
  content,
  compact = false,
  frontmatterTitle = 'Metadata (YAML Frontmatter)',
  onOpenExternalUrl,
}: MarkdownRendererProps) {
  const { entries, body } = splitFrontmatter(content);
  const lines = body.split('\n');
  const blocks: ReactNode[] = [];
  let idx = 0;

  while (idx < lines.length) {
    const line = lines[idx];
    const trimmed = line.trim();

    if (!trimmed) {
      idx++;
      continue;
    }

    // Fenced code block
    if (trimmed.startsWith('```')) {
      const lang = trimmed.slice(3).trim();
      const buf: string[] = [];
      idx++;
      while (idx < lines.length && !lines[idx].trim().startsWith('```')) {
        buf.push(lines[idx]);
        idx++;
      }
      idx++;
      blocks.push(<CodeBlock key={`b-${blocks.length}`} lang={lang} code={buf.join('\n')} />);
      continue;
    }

    // Horizontal rule
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      blocks.push(<hr key={`b-${blocks.length}`} className="my-3 border-t opacity-40" style={{ borderColor: 'var(--border-main)' }} />);
      idx++;
      continue;
    }

    // Headings
    const hm = line.match(/^(#{1,6})\s+(.*)$/);
    if (hm) {
      const lvl = hm[1].length;
      const text = hm[2].trim();
      const cls =
        lvl === 1
          ? compact
            ? 'text-sm font-bold pb-1 border-b mt-2 mb-1.5'
            : 'text-base font-bold pb-1.5 border-b mt-3 mb-2'
          : lvl === 2
            ? compact
              ? 'text-xs font-bold mt-2.5 mb-1'
              : 'text-sm font-semibold mt-4 mb-1.5'
            : 'text-xs font-semibold mt-2.5 mb-1';
      blocks.push(
        <div key={`b-${blocks.length}`} className={cls} style={lvl === 1 ? { borderColor: 'var(--border-main)' } : undefined}>
          {renderInline(text, onOpenExternalUrl)}
        </div>
      );
      idx++;
      continue;
    }

    // Markdown table
    if (trimmed.includes('|') && idx + 1 < lines.length && isSeparatorRow(lines[idx + 1])) {
      const headers = parseTableRow(line);
      idx += 2;
      const rows: string[][] = [];
      while (idx < lines.length && lines[idx].trim().includes('|') && !lines[idx].trim().startsWith('```')) {
        rows.push(parseTableRow(lines[idx]));
        idx++;
      }
      blocks.push(
        <div
          key={`b-${blocks.length}`}
          className="my-2.5 overflow-x-auto rounded-lg border"
          style={{ borderColor: 'var(--border-main)' }}
        >
          <table className="w-full text-left border-collapse text-[11px]">
            <thead style={{ background: 'var(--bg-sidebar)' }}>
              <tr>
                {headers.map((h, ci) => (
                  <th key={ci} className="px-2.5 py-1.5 font-semibold border-b" style={{ borderColor: 'var(--border-main)' }}>
                    {renderInline(h, onOpenExternalUrl)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {rows.map((r, ri) => (
                <tr key={ri} className="border-b last:border-b-0" style={{ borderColor: 'var(--border-main)' }}>
                  {headers.map((_, ci) => (
                    <td key={ci} className="px-2.5 py-1.5 align-top">
                      {renderInline(r[ci] || '', onOpenExternalUrl)}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      );
      continue;
    }

    // Blockquote
    if (trimmed.startsWith('>')) {
      const qLines: string[] = [];
      while (idx < lines.length && lines[idx].trim().startsWith('>')) {
        qLines.push(lines[idx].trim().replace(/^>\s?/, ''));
        idx++;
      }
      blocks.push(
        <blockquote
          key={`b-${blocks.length}`}
          className="my-2 pl-3 border-l-2 italic text-[11px] space-y-1 opacity-90"
          style={{ borderColor: 'var(--accent)', color: 'var(--text-muted)' }}
        >
          {qLines.map((ql, qi) => (
            <p key={qi}>{renderInline(ql, onOpenExternalUrl)}</p>
          ))}
        </blockquote>
      );
      continue;
    }

    // Unordered & task lists
    if (/^\s*[-*+]\s+/.test(line)) {
      const items: { indent: number; text: string; task?: boolean }[] = [];
      while (idx < lines.length && /^\s*[-*+]\s+/.test(lines[idx])) {
        const m = lines[idx].match(/^(\s*)[-*+]\s+(.*)$/);
        if (m) {
          const tm = m[2].match(/^\[([ xX])\]\s+(.*)$/);
          if (tm) {
            items.push({ indent: Math.floor(m[1].length / 2), text: tm[2], task: tm[1].toLowerCase() === 'x' });
          } else {
            items.push({ indent: Math.floor(m[1].length / 2), text: m[2] });
          }
        }
        idx++;
      }
      blocks.push(
        <ul key={`b-${blocks.length}`} className="my-1.5 space-y-1">
          {items.map((it, ii) => (
            <li
              key={ii}
              className="flex items-start gap-2 leading-relaxed"
              style={{ paddingLeft: `${Math.min(it.indent, 3) * 14}px` }}
            >
              {it.task !== undefined ? (
                <span
                  className={`mt-1 w-3 h-3 rounded border flex items-center justify-center shrink-0 ${
                    it.task
                      ? 'border-emerald-400 bg-emerald-500/20 text-emerald-300'
                      : 'border-white/25'
                  }`}
                >
                  {it.task && <Check size={8} />}
                </span>
              ) : (
                <span className="mt-1.5 w-1.5 h-1.5 rounded-full shrink-0" style={{ background: 'var(--accent)' }} />
              )}
              <span className={`flex-1 min-w-0 ${it.task ? 'line-through opacity-70' : ''}`}>
                {renderInline(it.text, onOpenExternalUrl)}
              </span>
            </li>
          ))}
        </ul>
      );
      continue;
    }

    // Ordered list
    if (/^\s*\d+\.\s+/.test(line)) {
      const items: { num: string; text: string }[] = [];
      while (idx < lines.length && /^\s*\d+\.\s+/.test(lines[idx])) {
        const m = lines[idx].match(/^\s*(\d+)\.\s+(.*)$/);
        if (m) items.push({ num: m[1], text: m[2] });
        idx++;
      }
      blocks.push(
        <ol key={`b-${blocks.length}`} className="my-1.5 space-y-1">
          {items.map((it, ii) => (
            <li key={ii} className="flex items-start gap-2 leading-relaxed">
              <span className="font-mono text-[10px] font-semibold mt-0.5 shrink-0 opacity-75">{it.num}.</span>
              <span className="flex-1 min-w-0">{renderInline(it.text, onOpenExternalUrl)}</span>
            </li>
          ))}
        </ol>
      );
      continue;
    }

    // Paragraph (coalesce consecutive plain lines)
    const pLines: string[] = [trimmed];
    idx++;
    while (
      idx < lines.length &&
      lines[idx].trim() !== '' &&
      !/^(#{1,6}\s+|```|>\s?|\s*[-*+]\s+|\s*\d+\.\s+|(-{3,}|\*{3,}|_{3,})$)/.test(lines[idx]) &&
      !(lines[idx].includes('|') && idx + 1 < lines.length && isSeparatorRow(lines[idx + 1]))
    ) {
      pLines.push(lines[idx].trim());
      idx++;
    }
    blocks.push(
      <p key={`b-${blocks.length}`} className="my-1.5 leading-relaxed">
        {renderInline(pLines.join(' '), onOpenExternalUrl)}
      </p>
    );
  }

  return (
    <div className={compact ? 'text-[11px] space-y-1' : 'text-xs space-y-1.5'}>
      {entries.length > 0 && (
        <div
          className="mb-3 rounded-xl border p-3 space-y-1.5"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-sidebar)' }}
        >
          <div className="text-[9px] font-semibold uppercase tracking-wider" style={{ color: 'var(--text-muted)' }}>
            {frontmatterTitle}
          </div>
          {entries.map((e) => (
            <div key={e.key} className="flex items-start gap-2 text-[11px]">
              <span className="font-mono text-[10px] px-1.5 py-0.5 rounded bg-sky-500/15 text-sky-300 shrink-0">
                {e.key}
              </span>
              <span className="leading-relaxed" style={{ color: 'var(--text-main)' }}>
                {e.value}
              </span>
            </div>
          ))}
        </div>
      )}
      {blocks.length > 0 ? (
        blocks
      ) : (
        <div className="opacity-60 italic">(No Markdown body content)</div>
      )}
    </div>
  );
}

interface MarkdownPreviewPaneProps {
  content: string;
  fileName?: string;
  mimeType?: string;
  frontmatterTitle?: string;
  maxHeightClass?: string;
  defaultRaw?: boolean;
  onOpenExternalUrl?: (url: string) => void;
}

/** Universal document viewer with Formatted Markdown / Raw toggle and 1-click Copy. */
export function MarkdownPreviewPane({
  content,
  fileName,
  mimeType,
  frontmatterTitle,
  maxHeightClass = 'max-h-[62vh]',
  defaultRaw,
  onOpenExternalUrl,
}: MarkdownPreviewPaneProps) {
  const isMD = isMarkdownFile(fileName, mimeType);
  const [view, setView] = useState<'formatted' | 'raw'>(
    defaultRaw !== undefined ? (defaultRaw ? 'raw' : 'formatted') : isMD ? 'formatted' : 'raw'
  );
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    setView(
      defaultRaw !== undefined ? (defaultRaw ? 'raw' : 'formatted') : isMD ? 'formatted' : 'raw'
    );
  }, [fileName, isMD, defaultRaw]);

  const handleCopy = () => {
    navigator.clipboard?.writeText(content || '').catch(() => {});
    setCopied(true);
    setTimeout(() => setCopied(false), 1500);
  };

  return (
    <div
      className="rounded-xl border overflow-hidden flex flex-col"
      style={{ background: 'var(--bg-app)', borderColor: 'var(--border-main)' }}
    >
      <div
        className="px-3 py-1.5 border-b flex items-center justify-between gap-2 text-[10px]"
        style={{ background: 'var(--bg-sidebar)', borderColor: 'var(--border-main)' }}
      >
        <div className="flex items-center gap-1">
          {isMD ? (
            <>
              <button
                type="button"
                onClick={() => setView('formatted')}
                className={`px-2 py-0.5 rounded-md border font-medium cursor-pointer transition-colors ${
                  view === 'formatted'
                    ? 'border-sky-400/50 bg-sky-500/15 text-sky-200'
                    : 'border-transparent opacity-70 hover:opacity-100'
                }`}
              >
                Formatted
              </button>
              <button
                type="button"
                onClick={() => setView('raw')}
                className={`px-2 py-0.5 rounded-md border font-medium cursor-pointer transition-colors ${
                  view === 'raw'
                    ? 'border-sky-400/50 bg-sky-500/15 text-sky-200'
                    : 'border-transparent opacity-70 hover:opacity-100'
                }`}
              >
                Raw
              </button>
            </>
          ) : (
            <span className="font-mono uppercase tracking-wider opacity-70">
              {fileName?.split('.').pop() || 'text'}
            </span>
          )}
        </div>
        <button
          type="button"
          onClick={handleCopy}
          className="inline-flex items-center gap-1 px-2 py-0.5 rounded border hover:opacity-100 opacity-80 cursor-pointer"
          style={{ borderColor: 'var(--border-main)', background: 'var(--bg-app)' }}
          title="Copy raw content"
        >
          {copied ? <Check size={10} className="text-emerald-400" /> : <Copy size={10} />}
          <span>{copied ? 'Copied' : 'Copy'}</span>
        </button>
      </div>

      <div className={`p-3.5 overflow-y-auto select-text ${maxHeightClass}`}>
        {view === 'formatted' && isMD ? (
          <MarkdownRenderer
            content={content}
            frontmatterTitle={frontmatterTitle}
            onOpenExternalUrl={onOpenExternalUrl}
          />
        ) : (
          <pre className="text-[11px] font-mono whitespace-pre-wrap break-words leading-relaxed">
            {content || '(empty file)'}
          </pre>
        )}
      </div>
    </div>
  );
}
