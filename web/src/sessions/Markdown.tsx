// A small, safe markdown renderer for session transcripts (UI-56): it builds
// React elements only, so raw HTML in the text is shown as text, never
// interpreted. Supported: paragraphs, line breaks, headings (#-###), bullet
// and numbered lists, fenced code blocks, inline code, **bold**, *italic* /
// _italic_ and [links](https://...) to http(s) and mailto URLs.
import type { ReactNode } from 'react'

const INLINE = /(`[^`]+`)|(\*\*[^*]+\*\*)|(\*[^*\s][^*]*\*|_[^_\s][^_]*_)|(\[[^\]]+\]\([^)\s]+\))/

function safeHref(href: string): string | null {
  return /^(https?:|mailto:)/i.test(href) ? href : null
}

function inline(text: string, key: string): ReactNode[] {
  const out: ReactNode[] = []
  let rest = text
  let n = 0
  while (rest !== '') {
    const m = INLINE.exec(rest)
    if (m === null) {
      out.push(rest)
      break
    }
    if (m.index > 0) out.push(rest.slice(0, m.index))
    const tok = m[0]
    const k = `${key}-${n++}`
    if (m[1] !== undefined) out.push(<code key={k}>{tok.slice(1, -1)}</code>)
    else if (m[2] !== undefined) out.push(<strong key={k}>{inline(tok.slice(2, -2), k)}</strong>)
    else if (m[3] !== undefined) out.push(<em key={k}>{inline(tok.slice(1, -1), k)}</em>)
    else {
      const [, label = '', href = ''] = /^\[([^\]]+)\]\(([^)\s]+)\)$/.exec(tok) ?? []
      const safe = safeHref(href)
      out.push(
        safe === null ? (
          tok
        ) : (
          <a key={k} href={safe} target="_blank" rel="noopener noreferrer">
            {inline(label, k)}
          </a>
        ),
      )
    }
    rest = rest.slice(m.index + tok.length)
  }
  return out
}

function lines(text: string, key: string): ReactNode[] {
  return text.split('\n').flatMap((l, i) => (i === 0 ? inline(l, `${key}.${i}`) : [<br key={`${key}.br${i}`} />, ...inline(l, `${key}.${i}`)]))
}

const BULLET = /^\s*[-*+]\s+/
const NUMBER = /^\s*\d+[.)]\s+/
const HEADING = /^(#{1,6})\s+(.*)$/

/** Renders markdown text as React elements, without raw HTML. */
export function Markdown({ text }: { text: string }) {
  const src = text.replace(/\r\n?/g, '\n').split('\n')
  const blocks: ReactNode[] = []
  let i = 0
  while (i < src.length) {
    const line = src[i]!
    const key = `b${i}`
    if (line.trim() === '') {
      i++
    } else if (line.trimStart().startsWith('```')) {
      const body: string[] = []
      i++
      while (i < src.length && !src[i]!.trimStart().startsWith('```')) body.push(src[i++]!)
      i++ // the closing fence
      blocks.push(
        <pre key={key}>
          <code>{body.join('\n')}</code>
        </pre>,
      )
    } else if (HEADING.test(line)) {
      const [, hashes = '', title = ''] = HEADING.exec(line) ?? []
      const level = Math.min(hashes.length + 3, 6)
      const Tag = `h${level}` as 'h4' | 'h5' | 'h6'
      blocks.push(<Tag key={key}>{inline(title, key)}</Tag>)
      i++
    } else if (BULLET.test(line) || NUMBER.test(line)) {
      const ordered = NUMBER.test(line)
      const re = ordered ? NUMBER : BULLET
      const items: ReactNode[] = []
      while (i < src.length && re.test(src[i]!)) {
        items.push(<li key={`${key}.${i}`}>{inline(src[i]!.replace(re, ''), `${key}.${i}`)}</li>)
        i++
      }
      blocks.push(ordered ? <ol key={key}>{items}</ol> : <ul key={key}>{items}</ul>)
    } else {
      const para: string[] = []
      while (
        i < src.length &&
        src[i]!.trim() !== '' &&
        !src[i]!.trimStart().startsWith('```') &&
        !HEADING.test(src[i]!) &&
        !BULLET.test(src[i]!) &&
        !NUMBER.test(src[i]!)
      )
        para.push(src[i++]!)
      blocks.push(<p key={key}>{lines(para.join('\n'), key)}</p>)
    }
  }
  return <div className="markdown">{blocks}</div>
}
