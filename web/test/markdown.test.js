import assert from 'node:assert/strict'
import { test } from 'node:test'
import { renderNote } from '../src/lib/markdown.js'

const html = (markdown) => renderNote(markdown).html

test('only https links become links', () => {
  for (const url of [
    'javascript:alert(1)', 'JaVaScRiPt:alert(1)', '&#106;avascript:alert(1)', 'java&#10;script:alert(1)',
    'data:text/html;base64,PHNjcmlwdD4=', 'vbscript:x', 'file:///C:/x', 'http://example.com', '//example.com', '/api/notes', '#/notes/1',
  ]) {
    for (const markdown of [`[x](${url})`, `[x](<${url}>)`, `[x][r]\n\n[r]: ${url}`, `<${url}>`]) {
      assert.doesNotMatch(html(markdown), /<a|href/i, markdown)
    }
  }
  assert.match(html('[x](https://example.com/)'), /<a href="https:\/\/example\.com\/" target="_blank" rel="noopener noreferrer">x<\/a>/)
  assert.match(html('<https://example.com/>'), /rel="noopener noreferrer"/)
})

test('plain addresses are not linked', () => {
  assert.doesNotMatch(html('see https://example.com'), /<a/)
})

test('raw HTML is shown as text', () => {
  const out = html('<script>alert(1)</script>\n\n<img src=x onerror=alert(1)> and <b onclick="x()">b</b>\n\n## <svg onload=x>\n')
  assert.doesNotMatch(out, /<(script|img|b|svg)\b/)
  assert.match(out, /&lt;script&gt;/)
})

test('attributes cannot be broken out of', () => {
  const out = html('[x](https://example.com/"onclick="alert(1) "t\\" onclick=\\"x")')
  assert.doesNotMatch(out, /<a[^>]*" onclick=/)
})

test('images are never loaded', () => {
  assert.doesNotMatch(html('![x](https://example.com/a.png) ![y][r]\n\n[r]: https://example.com/b.png'), /<img/)
})

test('time links are marked', () => {
  assert.match(html('([1:05](https://www.youtube.com/watch?v=a&t=65s))'), /class="time">1:05</)
  assert.doesNotMatch(html('[Channel](https://www.youtube.com/)'), /class=/)
})

test('the outline splits titles and times', () => {
  const { outline, html: out } = renderNote([
    '# Title', '## Özet', '## `git` ve **CI** ([1:05](https://www.youtube.com/watch?v=a&t=65s))', '### Local (1:02:03)', '## 3 kural (kısa)',
  ].join('\n\n'))
  assert.deepEqual(outline, [
    { id: 's1', level: 2, title: 'Özet', time: '' },
    { id: 's2', level: 2, title: 'git ve CI', time: '1:05' },
    { id: 's3', level: 3, title: 'Local', time: '1:02:03' },
    { id: 's4', level: 2, title: '3 kural (kısa)', time: '' },
  ])
  assert.match(out, /<h2 id="s2" tabindex="-1">/)
})

test('the title and the source are left to the page', () => {
  const note = '# Title\n\n**Kaynak:** [Channel](https://www.youtube.com/watch?v=a) (1:00)\n\n## Özet\n\nText'
  const { html: body, full } = renderNote(note)
  assert.match(body, /^<h2 id="s1"/)
  assert.doesNotMatch(body, /Title|Kaynak/)
  assert.match(full, /<h1>Title<\/h1>[^]*Kaynak[^]*Text/)
  // Nothing is lost when a note looks different.
  assert.match(html('# Only a title\n\nText'), /Only a title[^]*Text/)
  assert.match(html('Text\n\n## Section'), /Text/)
})

test('things to try get checkboxes', () => {
  const note = '# T\n\n## Özet\n\n- point\n\n## Denenecekler\n\n- Run `a <b>` now\n  - detail\n- Second\n\n## Other\n\n- point'
  const { html: body, full, things } = renderNote(note, ['Second'])
  assert.deepEqual(things, ['Run a <b> now', 'Second'])
  assert.equal(body.match(/<input/g).length, 2)
  assert.match(body, /<label><input type="checkbox" data-thing="0">Run <code>a &lt;b&gt;<\/code> now<\/label>/)
  assert.match(body, /data-thing="1" checked>Second<\/label>/)
  assert.doesNotMatch(full, /<input|<label|class="thing"/) // the copied text
  assert.equal(renderNote('## Things to try\n\n- a\n\n- b').things.length, 2)
  assert.deepEqual(renderNote('## Summary\n\n- a').things, [])
})
