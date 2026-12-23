import { Fragment, type ReactNode } from 'react'

interface Props {
  markdown: string
  className?: string
}

type Align = 'left' | 'center' | 'right'

function isSafeHref(raw: string): boolean {
  const s = raw.trim().toLowerCase()
  return (
    s.startsWith('https://') ||
    s.startsWith('http://') ||
    s.startsWith('/') ||
    s.startsWith('./') ||
    s.startsWith('#')
  )
}

function renderInline(text: string): ReactNode[] {
  const nodes: ReactNode[] = []
  const tokenRe = /(`[^`\n]+`|\*\*[^*\n]+\*\*|\*[^*\n]+\*|\[[^\]\n]+\]\([^)\n]+\))/g
  let last = 0
  let m: RegExpExecArray | null
  let key = 0

  while ((m = tokenRe.exec(text)) !== null) {
    if (m.index > last) {
      nodes.push(text.slice(last, m.index))
    }
    const tok = m[0]
    if (tok.startsWith('`') && tok.endsWith('`')) {
      nodes.push(
        <code
          key={key++}
          className="px-1.5 py-0.5 text-[11px] font-mono border"
          style={{
            background: 'var(--surface)',
            borderColor: 'var(--border)',
            color: 'var(--accent-2)',
          }}
        >
          {tok.slice(1, -1)}
        </code>,
      )
    } else if (tok.startsWith('**') && tok.endsWith('**')) {
      nodes.push(
        <strong key={key++} className="font-semibold" style={{ color: 'var(--text)' }}>
          {renderInline(tok.slice(2, -2))}
        </strong>,
      )
    } else if (tok.startsWith('*') && tok.endsWith('*')) {
      nodes.push(
        <em key={key++} className="italic" style={{ color: 'var(--text-2)' }}>
          {renderInline(tok.slice(1, -1))}
        </em>,
      )
    } else if (tok.startsWith('[')) {
      const splitIdx = tok.indexOf('](')
      const label = tok.slice(1, splitIdx)
      const href = tok.slice(splitIdx + 2, -1).trim()
      if (isSafeHref(href)) {
        const external = href.startsWith('http://') || href.startsWith('https://')
        nodes.push(
          <a
            key={key++}
            href={href}
            target={external ? '_blank' : undefined}
            rel={external ? 'noreferrer' : undefined}
            className="underline underline-offset-2 text-sky-400 hover:text-sky-300"
          >
            {label}
          </a>,
        )
      } else {
        nodes.push(label)
      }
    }
    last = m.index + tok.length
  }
  if (last < text.length) {
    nodes.push(text.slice(last))
  }
  return nodes
}

function splitTableRow(line: string): string[] {
  const trimmed = line.trim().replace(/^\|/, '').replace(/\|$/, '')
  return trimmed.split('|').map((cell) => cell.trim())
}

function isTableSeparator(line: string): Align[] | null {
  const trimmed = line.trim()
  if (!trimmed.includes('|')) return null
  const cells = splitTableRow(trimmed)
  if (cells.length === 0) return null
  const aligns: Align[] = []
  for (const c of cells) {
    if (!/^:?-{2,}:?$/.test(c)) return null
    if (c.startsWith(':') && c.endsWith(':')) aligns.push('center')
    else if (c.endsWith(':')) aligns.push('right')
    else aligns.push('left')
  }
  return aligns
}

function isTableHeaderStart(lines: string[], idx: number): boolean {
  if (idx + 1 >= lines.length) return false
  return lines[idx].includes('|') && isTableSeparator(lines[idx + 1]) !== null
}

/**
 * Lightweight XSS-safe Markdown preview renderer tailored for Wiki ledgers and QA cards.
 */
export function MarkdownPreview({ markdown, className = '' }: Props) {
  const normalized = markdown.replace(/\r\n/g, '\n').trim()
  if (!normalized) {
    return (
      <div className={`text-xs ${className}`} style={{ color: 'var(--text-3)' }}>
        暂无内容
      </div>
    )
  }

  const lines = normalized.split('\n')
  const blocks: ReactNode[] = []
  let i = 0
  let bKey = 0

  while (i < lines.length) {
    const line = lines[i]
    const trimmed = line.trim()

    if (!trimmed) {
      i++
      continue
    }

    // Fenced code block
    if (trimmed.startsWith('```')) {
      const lang = trimmed.slice(3).trim()
      const codeLines: string[] = []
      i++
      while (i < lines.length && !lines[i].trim().startsWith('```')) {
        codeLines.push(lines[i])
        i++
      }
      if (i < lines.length) i++
      blocks.push(
        <div
          key={bKey++}
          className="border overflow-x-auto"
          style={{ borderColor: 'var(--border)', background: 'var(--bg)' }}
        >
          {lang && (
            <div
              className="px-3 py-1 text-[10px] font-mono border-b"
              style={{ borderColor: 'var(--border)', color: 'var(--text-3)' }}
            >
              {lang}
            </div>
          )}
          <pre className="p-3 m-0 text-[11px] font-mono leading-relaxed" style={{ color: 'var(--text-2)' }}>
            <code>{codeLines.join('\n')}</code>
          </pre>
        </div>,
      )
      continue
    }

    // Horizontal rule
    if (/^(-{3,}|\*{3,}|_{3,})$/.test(trimmed)) {
      blocks.push(<hr key={bKey++} className="border-0 border-t my-2" style={{ borderColor: 'var(--border)' }} />)
      i++
      continue
    }

    // Heading (# .. ####)
    const headingMatch = /^(#{1,4})\s+(.+)$/.exec(trimmed)
    if (headingMatch) {
      const level = headingMatch[1].length
      const content = renderInline(headingMatch[2])
      if (level === 1) {
        blocks.push(
          <h1
            key={bKey++}
            className="text-base font-semibold pb-2 border-b mt-1 first:mt-0"
            style={{ borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            {content}
          </h1>,
        )
      } else if (level === 2) {
        blocks.push(
          <h2
            key={bKey++}
            className="text-sm font-semibold pt-2 pb-1 border-b"
            style={{ borderColor: 'var(--border)', color: 'var(--text)' }}
          >
            {content}
          </h2>,
        )
      } else {
        blocks.push(
          <h3 key={bKey++} className="text-xs font-semibold pt-1.5" style={{ color: 'var(--text)' }}>
            {content}
          </h3>,
        )
      }
      i++
      continue
    }

    // GFM Pipe Table
    if (isTableHeaderStart(lines, i)) {
      const headers = splitTableRow(lines[i])
      const aligns = isTableSeparator(lines[i + 1]) ?? headers.map(() => 'left' as Align)
      i += 2
      const bodyRows: string[][] = []
      while (i < lines.length && lines[i].trim().includes('|') && !lines[i].trim().startsWith('```')) {
        bodyRows.push(splitTableRow(lines[i]))
        i++
      }
      blocks.push(
        <div key={bKey++} className="overflow-x-auto border" style={{ borderColor: 'var(--border)' }}>
          <table className="w-full text-xs tabular-nums">
            <thead>
              <tr style={{ background: 'var(--surface)' }}>
                {headers.map((h, idx) => (
                  <th
                    key={idx}
                    className="px-3 py-2 font-semibold whitespace-nowrap"
                    style={{ textAlign: aligns[idx] ?? 'left', color: 'var(--text)' }}
                  >
                    {renderInline(h)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {bodyRows.map((row, rIdx) => (
                <tr key={rIdx}>
                  {headers.map((_, cIdx) => (
                    <td
                      key={cIdx}
                      className="px-3 py-2 align-top"
                      style={{ textAlign: aligns[cIdx] ?? 'left', color: 'var(--text-2)' }}
                    >
                      {renderInline(row[cIdx] ?? '')}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      )
      continue
    }

    // Blockquote
    if (trimmed.startsWith('>')) {
      const quoteLines: string[] = []
      while (i < lines.length && lines[i].trim().startsWith('>')) {
        quoteLines.push(lines[i].trim().replace(/^>\s?/, ''))
        i++
      }
      blocks.push(
        <blockquote
          key={bKey++}
          className="pl-3 py-1.5 border-l-2 text-xs leading-relaxed m-0"
          style={{ borderColor: 'var(--accent-2)', background: 'var(--surface)', color: 'var(--text-2)' }}
        >
          {quoteLines.map((ql, qIdx) => (
            <Fragment key={qIdx}>
              {qIdx > 0 && <br />}
              {renderInline(ql)}
            </Fragment>
          ))}
        </blockquote>,
      )
      continue
    }

    // Unordered list
    if (/^[-*+]\s+/.test(trimmed)) {
      const items: string[] = []
      while (i < lines.length && /^[-*+]\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^[-*+]\s+/, ''))
        i++
      }
      blocks.push(
        <ul key={bKey++} className="list-disc pl-5 space-y-1 text-xs leading-relaxed m-0" style={{ color: 'var(--text-2)' }}>
          {items.map((it, idx) => (
            <li key={idx}>{renderInline(it)}</li>
          ))}
        </ul>,
      )
      continue
    }

    // Ordered list
    if (/^\d+\.\s+/.test(trimmed)) {
      const items: string[] = []
      while (i < lines.length && /^\d+\.\s+/.test(lines[i].trim())) {
        items.push(lines[i].trim().replace(/^\d+\.\s+/, ''))
        i++
      }
      blocks.push(
        <ol key={bKey++} className="list-decimal pl-5 space-y-1 text-xs leading-relaxed m-0" style={{ color: 'var(--text-2)' }}>
          {items.map((it, idx) => (
            <li key={idx}>{renderInline(it)}</li>
          ))}
        </ol>,
      )
      continue
    }

    // Paragraph (stop at next block marker)
    const paraLines: string[] = []
    while (i < lines.length) {
      const cur = lines[i].trim()
      if (
        !cur ||
        cur.startsWith('```') ||
        cur.startsWith('>') ||
        /^(#{1,4})\s+/.test(cur) ||
        /^(-{3,}|\*{3,}|_{3,})$/.test(cur) ||
        /^[-*+]\s+/.test(cur) ||
        /^\d+\.\s+/.test(cur) ||
        isTableHeaderStart(lines, i)
      ) {
        break
      }
      paraLines.push(cur)
      i++
    }
    blocks.push(
      <p key={bKey++} className="text-xs leading-relaxed m-0" style={{ color: 'var(--text-2)' }}>
        {paraLines.map((pl, pIdx) => (
          <Fragment key={pIdx}>
            {pIdx > 0 && <br />}
            {renderInline(pl)}
          </Fragment>
        ))}
      </p>,
    )
  }

  return <div className={`space-y-3 ${className}`}>{blocks}</div>
}
