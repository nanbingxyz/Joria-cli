package notetext

import (
	"bytes"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"
	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	markdownhtml "github.com/yuin/goldmark/renderer/html"
	"golang.org/x/net/html"
)

// HTML is an intermediate representation. Only text and image descriptions
// reach the output. Tags, attributes, scripts and styles are never emitted.
var markdown = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
	goldmark.WithRendererOptions(markdownhtml.WithUnsafe()),
)

func plainText(content string) string {
	var rendered bytes.Buffer
	if err := markdown.Convert([]byte(content), &rendered); err != nil {
		return content
	}

	var text strings.Builder
	var hidden string
	tokenizer := html.NewTokenizer(&rendered)
	for {
		kind := tokenizer.Next()
		switch kind {
		case html.ErrorToken:
			return text.String()
		case html.TextToken:
			if hidden == "" {
				text.Write(tokenizer.Text())
			}
		case html.StartTagToken, html.EndTagToken, html.SelfClosingTagToken:
			tag := tokenizer.Token()
			if hidden != "" {
				if kind == html.EndTagToken && tag.Data == hidden {
					hidden = ""
				}
				continue
			}
			switch tag.Data {
			case "script", "style", "template":
				if kind == html.StartTagToken {
					hidden = tag.Data
				}
			case "img":
				for _, attribute := range tag.Attr {
					if attribute.Key == "alt" {
						text.WriteString(attribute.Val)
						break
					}
				}
			case "address", "article", "aside", "blockquote", "br", "div", "figcaption",
				"figure", "footer", "h1", "h2", "h3", "h4", "h5", "h6", "header", "hr",
				"li", "main", "nav", "p", "pre", "section", "td", "th", "tr":
				text.WriteByte(' ')
			}
		}
	}
}

func Preview(content string, limit int) string {
	text := strings.Join(strings.Fields(plainText(content)), " ")
	rest := text
	state := -1
	for count := 0; count < limit && rest != ""; count++ {
		_, rest, _, state = uniseg.FirstGraphemeClusterInString(rest, state)
	}
	return text[:len(text)-len(rest)]
}

func WordCount(content string) int {
	remaining := plainText(content)
	total := 0
	state := -1
	for remaining != "" {
		var segment string
		segment, remaining, state = uniseg.FirstWordInString(remaining, state)
		nonHanWord := false
		for _, char := range segment {
			switch {
			case unicode.Is(unicode.Han, char):
				total++
			case unicode.IsLetter(char) || unicode.IsNumber(char):
				nonHanWord = true
			}
		}
		if nonHanWord {
			total++
		}
	}
	return total
}
