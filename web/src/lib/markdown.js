import MarkdownIt from 'markdown-it'

const clock = String.raw`\d{1,3}(?::\d{2}){1,2}`
const clockOnly = new RegExp(`^${clock}$`)
const trailingClock = new RegExp(String.raw`\s*\((${clock})\)$`)

const md = new MarkdownIt({ html: false, linkify: false })
// An image would be loaded from another server without a click.
md.disable('image')
md.validateLink = (url) => /^https:\/\//i.test(url)

md.renderer.rules.link_open = (tokens, i, options, env, self) => {
  tokens[i].attrSet('target', '_blank')
  tokens[i].attrSet('rel', 'noopener noreferrer')
  if (clockOnly.test(tokens[i + 1]?.content ?? '')) tokens[i].attrSet('class', 'time')
  return self.renderToken(tokens, i, options)
}
// Wide tables scroll on their own instead of widening the page.
md.renderer.rules.table_open = () => '<div class="table-scroll"><table>\n'
md.renderer.rules.table_close = () => '</table></div>\n'

/**
 * Renders a note without its title and source, which the page shows itself.
 * full is the whole note. The outline lists the headings below the title; its
 * ids are also set on the headings in the HTML.
 */
export function renderNote(markdown) {
  const env = {}
  const tokens = md.parse(markdown, env)
  const outline = []
  tokens.forEach((token, i) => {
    if (token.type !== 'heading_open' || token.tag === 'h1') return
    const id = `s${outline.length + 1}`
    const text = plainText(tokens[i + 1])
    token.attrSet('id', id)
    token.attrSet('tabindex', '-1')
    outline.push({
      id,
      level: Number(token.tag.slice(1)),
      title: text.replace(trailingClock, ''),
      time: text.match(trailingClock)?.[1] ?? '',
    })
  })
  const start = tokens.findIndex((t) => t.type === 'heading_open' && t.tag === 'h2')
  const body = tokens[0]?.tag === 'h1' && start > 0 ? tokens.slice(start) : tokens
  const render = (list) => md.renderer.render(list, md.options, env)
  return { html: render(body), full: render(tokens), outline }
}

function plainText(inline) {
  return inline.children
    .filter((t) => t.type === 'text' || t.type === 'code_inline' || t.type === 'text_special')
    .map((t) => t.content)
    .join('')
    .trim()
}
