package library

import "strings"

// PreviewLine is a line of a page's preview (Preview): a paragraph's words, plain, and what its style was.
type PreviewLine struct {
	Text    string
	Heading int  // 1 to 6 for a heading, 0 for none
	List    int  // the kind of list it is an item of (ListBullets…), ListNone for none
	Checked bool // a task done
	Quote   bool
	Code    bool
	Indent  int
}

// Preview is the start of the page's text as a preview shows it (#718): its first n paragraphs that have words, each
// plain, an object as the words it stands for (a page's title, a day). It is read again only when the page changed.
func (p *Page) Preview(n int) []PreviewLine {
	if p.previewOf.Equal(p.Modified) && p.previewAt == p.Writes && !p.Modified.IsZero() && p.previewN >= n {
		return p.preview[:min(n, len(p.preview))]
	}
	body, err := p.Body()
	if err != nil {
		return nil
	}
	lines := PreviewOf(DocOfBody(body), n)
	p.preview, p.previewN, p.previewOf, p.previewAt = lines, n, p.Modified, p.Writes
	return lines
}

// DocOfBody is the document a body holds: its JSON's, or a body of Markdown read as the editor would.
func DocOfBody(body string) Doc {
	if d, err := DecodeBody(body); err == nil {
		return d
	}
	return ImportMarkdown(Format.Markdown(body))
}

// PreviewOf is d's first n paragraphs that have words, as Preview has them.
func PreviewOf(d Doc, n int) []PreviewLine {
	var out []PreviewLine
	for _, para := range d {
		if len(out) >= n {
			break
		}
		var b strings.Builder
		for _, r := range para.R {
			switch {
			case r.O == nil:
				b.WriteString(r.T)
			case r.O.Alias != "":
				b.WriteString(r.O.Alias)
			case r.O.K == "page" || r.O.K == "date" || r.O.K == "file":
				b.WriteString(r.O.Target)
			}
		}
		text := strings.Join(strings.Fields(b.String()), " ")
		if text == "" {
			continue
		}
		line := PreviewLine{Text: text}
		if s := para.S; s != nil {
			line.Heading, line.List, line.Checked, line.Quote, line.Code, line.Indent = s.Heading, s.List, s.Checked, s.Quote, s.CodeBlock, s.Indent
		}
		out = append(out, line)
	}
	return out
}
