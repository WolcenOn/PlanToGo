// Package radar collects public, explicitly configured RSS and Atom feeds.
package radar

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const maxFeedBytes = 4 << 20

type Item struct {
	Kind         string
	URL          string
	Title        string
	Summary      string
	PublishedAt  *time.Time
	StartDate    *string
	EndDate      *string
	Category     string
	Venue        string
	Schedule     string
	Province     string
	Municipality string
	Price        string
	Poster       string
	Ticket       string
	Lineup       string
	DetailsKnown bool
	Website      string
	Showtime     *time.Time
}

type feedDocument struct {
	XMLName xml.Name
	Channel struct {
		Items []rssItem `xml:"item"`
	} `xml:"channel"`
	Items   []rssItem   `xml:"item"`
	Entries []atomEntry `xml:"entry"`
}

type rssItem struct {
	Title       string `xml:"title"`
	Link        string `xml:"link"`
	Description string `xml:"description"`
	Published   string `xml:"pubDate"`
	Date        string `xml:"date"`
}

type atomLink struct {
	Rel  string `xml:"rel,attr"`
	Href string `xml:"href,attr"`
}

type atomEntry struct {
	Title     string     `xml:"title"`
	Summary   string     `xml:"summary"`
	Content   string     `xml:"content"`
	Published string     `xml:"published"`
	Updated   string     `xml:"updated"`
	Links     []atomLink `xml:"link"`
}

var tags = regexp.MustCompile(`<[^>]*>`)
var whitespace = regexp.MustCompile(`\s+`)

func plainText(s string, maxRunes int) string {
	s = html.UnescapeString(s)
	s = strings.TrimSpace(whitespace.ReplaceAllString(tags.ReplaceAllString(s, " "), " "))
	s = strings.ReplaceAll(s, "\x00", "")
	if utf8.RuneCountInString(s) > maxRunes {
		s = strings.TrimSpace(string([]rune(s)[:maxRunes-1])) + "…"
	}
	return s
}

// CanonicalURL removes common tracking parameters and fragments without changing identifiers.
func CanonicalURL(base *url.URL, raw string) string {
	raw = strings.TrimSpace(raw)
	u, err := url.Parse(raw)
	if err != nil || raw == "" {
		return ""
	}
	u = base.ResolveReference(u)
	if (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return ""
	}
	u.Host = strings.ToLower(u.Host)
	u.Fragment = ""
	q := u.Query()
	for k := range q {
		lower := strings.ToLower(k)
		if strings.HasPrefix(lower, "utm_") || lower == "fbclid" || lower == "gclid" {
			q.Del(k)
		}
	}
	u.RawQuery = q.Encode()
	return u.String()
}

func publishedDate(s string) *time.Time {
	s = strings.TrimSpace(s)
	for _, format := range []string{time.RFC3339Nano, time.RFC1123Z, time.RFC1123, time.RFC822Z, time.RFC822, time.RFC850, time.ANSIC} {
		if d, err := time.Parse(format, s); err == nil {
			t := d.UTC()
			return &t
		}
	}
	return nil
}

// Some official bulletins still publish ISO-8859-1 XML.
func feedCharsetReader(charset string, r io.Reader) (io.Reader, error) {
	switch strings.ToLower(charset) {
	case "utf-8", "utf8", "us-ascii":
		return r, nil
	case "iso-8859-1", "latin1", "latin-1":
		data, err := io.ReadAll(r)
		if err != nil {
			return nil, err
		}
		var decoded strings.Builder
		for _, b := range data {
			decoded.WriteRune(rune(b))
		}
		return strings.NewReader(decoded.String()), nil
	default:
		return nil, fmt.Errorf("unsupported feed charset %q", charset)
	}
}

func parseFeed(r io.Reader, base *url.URL) ([]Item, error) {
	data, err := io.ReadAll(io.LimitReader(r, maxFeedBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFeedBytes {
		return nil, errors.New("feed exceeds size limit")
	}
	var doc feedDocument
	decoder := xml.NewDecoder(bytes.NewReader(data))
	decoder.CharsetReader = feedCharsetReader
	if err := decoder.Decode(&doc); err != nil {
		return nil, fmt.Errorf("invalid feed XML: %w", err)
	}
	if doc.XMLName.Local != "rss" && doc.XMLName.Local != "RDF" && doc.XMLName.Local != "feed" {
		return nil, errors.New("unsupported feed format")
	}
	items := make([]Item, 0)
	seen := make(map[string]bool)
	add := func(rawURL, title, summary, published string) {
		u := CanonicalURL(base, rawURL)
		title = plainText(title, 400)
		if u == "" || title == "" || seen[u] {
			return
		}
		seen[u] = true
		items = append(items, Item{
			URL:         u,
			Title:       title,
			Summary:     plainText(summary, 240),
			PublishedAt: publishedDate(published),
		})
	}
	for _, entry := range append(doc.Channel.Items, doc.Items...) {
		published := entry.Published
		if published == "" {
			published = entry.Date
		}
		add(entry.Link, entry.Title, entry.Description, published)
	}
	for _, entry := range doc.Entries {
		link := ""
		for _, candidate := range entry.Links {
			if candidate.Rel == "" || candidate.Rel == "alternate" {
				link = candidate.Href
				break
			}
		}
		// Updated is not necessarily the actual publication date.
		add(link, entry.Title, entry.Summary, entry.Published)
	}
	if len(items) == 0 && len(doc.Channel.Items)+len(doc.Items)+len(doc.Entries) > 0 {
		return nil, errors.New("feed entries have no valid title and link")
	}
	return items, nil
}

func newFeedClient() *http.Client {
	return &http.Client{
		Timeout: 25 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 || req.URL.Scheme != "https" ||
				!strings.EqualFold(strings.TrimPrefix(req.URL.Hostname(), "www."), strings.TrimPrefix(via[0].URL.Hostname(), "www.")) {
				return errors.New("feed redirect outside configured host")
			}
			return nil
		},
	}
}

// A conservative title-only filter for general-interest official channels.
var culturalTerms = []string{
	"cultura", "cultural", "museo", "patrimonio histórico", "patrimonio cultural",
	"histórico artístico", "biblioteca", "archivo histórico", "artes escénicas",
	"artes visuales", "artístico", "artística", "flamenco", "teatro", "cine",
	"cinematograf", "literatura", "literario", "música", "musical", "exposición",
	"audiovisual", "danza", "festival", "lectura", "creación artística",
}

func culturalMatch(title string) bool {
	words := strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return !unicode.IsLetter(r) })
	normalized := " " + strings.Join(words, " ") + " "
	for _, term := range culturalTerms {
		if strings.Contains(normalized, " "+term+" ") || strings.Contains(normalized, " "+term+"s ") || strings.Contains(normalized, " "+term+"es ") {
			return true
		}
	}
	for _, word := range words {
		if strings.HasPrefix(word, "cinematograf") || strings.HasPrefix(word, "cinematógraf") {
			return true
		}
	}
	return false
}
