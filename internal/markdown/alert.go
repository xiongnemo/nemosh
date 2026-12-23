package markdown

import "strings"

// GitHub's alerts, which cmark-gfm does not have: GitHub finds them in what cmark-gfm made of
// the page, and these rules are what its renderer was measured doing (markdown_test.go). A
// blockquote at the top of the document is an alert when the text its first paragraph begins
// with is [!NOTE], [!TIP], [!IMPORTANT], [!WARNING] or [!CAUTION], in any case, and the line
// ends there, with more in the quote after it. The marker is taken off; what follows it on the
// next line is the start of the quote's text.

var alertNames = [...]string{AlertNote: "[!NOTE]", AlertTip: "[!TIP]", AlertImportant: "[!IMPORTANT]", AlertWarning: "[!WARNING]", AlertCaution: "[!CAUTION]"}

func markAlerts(doc *Node) {
	for quote := doc.FirstChild; quote != nil; quote = quote.Next {
		if quote.Kind != BlockQuote {
			continue
		}
		paragraph := quote.FirstChild
		if paragraph == nil || paragraph.Kind != Paragraph || paragraph.FirstChild == nil || paragraph.FirstChild.Kind != Text {
			continue
		}
		marker := paragraph.FirstChild
		alert := alertNamed(marker.Literal)
		if alert == AlertNone {
			continue
		}
		switch after := marker.Next; {
		case after == nil && paragraph.Next != nil:
			paragraph.unlink()
		case after != nil && (after.Kind == SoftBreak || after.Kind == HardBreak):
			marker.unlink()
			after.unlink()
		default:
			continue
		}
		quote.Alert = alert
	}
}

func alertNamed(text string) Alert {
	for alert, name := range alertNames {
		if name != "" && strings.EqualFold(text, name) {
			return Alert(alert)
		}
	}
	return AlertNone
}
