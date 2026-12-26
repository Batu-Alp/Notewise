-- The notes are a model's text about an untrusted video. HTML becomes plain
-- text, and only https links and no pictures are kept.
function RawInline(raw)
  return pandoc.Str(raw.text)
end

function RawBlock(raw)
  return pandoc.Para({ pandoc.Str(raw.text) })
end

function Link(link)
  if not link.target:match("^https://") then
    return link.content
  end
end

function Image(image)
  return image.caption
end
