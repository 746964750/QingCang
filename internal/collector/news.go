package collector

import (
	"context"
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// NewsItem is one item fetched from a news source. PublishedAt is RFC3339 in
// the local timezone so SQLite string ordering matches publication order.
type NewsItem struct {
	Source      string `json:"source"`
	SourceID    string `json:"sourceId"`
	Title       string `json:"title"`
	URL         string `json:"url"`
	PublishedAt string `json:"publishedAt"`
	Summary     string `json:"summary"`
	Content     string `json:"content"`
}

// NewsFetchResult reports one aggregation pass. A single broken source does
// not abort the others; the caller surfaces Errors in the refresh response.
type NewsFetchResult struct {
	Items   []NewsItem `json:"items"`
	Sources []string   `json:"sources"`
	Errors  []string   `json:"errors"`
}

// FetchAllNews fetches the three primary sources sequentially. Sequential
// calls keep the per-source rate below one request per two seconds and avoid
// hammering the endpoints when the scheduler runs every ten minutes.
func FetchAllNews(ctx context.Context, client *http.Client, limitPerSource int) NewsFetchResult {
	if limitPerSource <= 0 {
		limitPerSource = 20
	}
	if client == nil {
		client = http.DefaultClient
	}
	if ctx == nil {
		ctx = context.Background()
	}
	out := NewsFetchResult{}
	fetchers := []struct {
		name string
		fn   func(context.Context, *http.Client, int) ([]NewsItem, error)
	}{
		{"eastmoney_rss", FetchEastmoneyNews},
		{"sina_7x24", FetchSinaNews},
		{"cls_roll", FetchCLSNews},
	}
	for i, f := range fetchers {
		if i > 0 {
			select {
			case <-ctx.Done():
				out.Errors = append(out.Errors, ctx.Err().Error())
				return out
			case <-time.After(300 * time.Millisecond):
			}
		}
		items, err := f.fn(ctx, client, limitPerSource)
		if err != nil {
			out.Errors = append(out.Errors, f.name+": "+err.Error())
			continue
		}
		out.Sources = append(out.Sources, f.name)
		out.Items = append(out.Items, items...)
	}
	return out
}

// FetchEastmoneyNews fetches the Eastmoney partner RSS feed.
func FetchEastmoneyNews(ctx context.Context, client *http.Client, limit int) ([]NewsItem, error) {
	body, err := fetchNewsBody(ctx, client, "https://rss.eastmoney.com/rss_partener.xml", "", 4<<20)
	if err != nil {
		return nil, err
	}
	return ParseEastmoneyRSS(body, limit)
}

type eastmoneyRSS struct {
	Channel struct {
		Items []struct {
			Title       string `xml:"title"`
			Link        string `xml:"link"`
			Description string `xml:"description"`
			PubDate     string `xml:"pubDate"`
			GUID        string `xml:"guid"`
		} `xml:"item"`
	} `xml:"channel"`
}

// ParseEastmoneyRSS parses the RSS document. The feed starts with a UTF-8 BOM,
// which encoding/xml rejects, so it is stripped first.
func ParseEastmoneyRSS(body []byte, limit int) ([]NewsItem, error) {
	body = []byte(strings.TrimPrefix(string(body), "\ufeff"))
	body = []byte(strings.TrimPrefix(string(body), "\xEF\xBB\xBF"))
	var doc eastmoneyRSS
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("collector: parse eastmoney rss: %w", err)
	}
	out := make([]NewsItem, 0, len(doc.Channel.Items))
	for _, it := range doc.Channel.Items {
		title := cleanHTMLText(it.Title)
		link := strings.TrimSpace(it.Link)
		if title == "" || link == "" {
			continue
		}
		summary := truncateRunes(cleanHTMLText(it.Description), 240)
		out = append(out, NewsItem{
			Source:      "eastmoney_rss",
			SourceID:    firstNonEmpty(strings.TrimSpace(it.GUID), link),
			Title:       title,
			URL:         link,
			PublishedAt: normalizeNewsTime(it.PubDate),
			Summary:     summary,
			Content:     summary,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

// FetchSinaNews fetches the Sina 7x24 finance live feed.
func FetchSinaNews(ctx context.Context, client *http.Client, limit int) ([]NewsItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	u := fmt.Sprintf("https://zhibo.sina.com.cn/api/zhibo/feed?zhibo_id=152&page=1&page_size=%d", limit)
	body, err := fetchNewsBody(ctx, client, u, "https://finance.sina.com.cn/", 4<<20)
	if err != nil {
		return nil, err
	}
	return ParseSinaNews(body, limit)
}

type sinaNewsResponse struct {
	Result struct {
		Status struct {
			Code int    `json:"code"`
			Msg  string `json:"msg"`
		} `json:"status"`
		Data struct {
			Feed struct {
				List []struct {
					ID         int64  `json:"id"`
					RichText   string `json:"rich_text"`
					CreateTime string `json:"create_time"`
					DocURL     string `json:"docurl"`
					Ext        string `json:"ext"`
				} `json:"list"`
			} `json:"feed"`
		} `json:"data"`
	} `json:"result"`
}

// ParseSinaNews parses the Sina live feed JSON.
func ParseSinaNews(body []byte, limit int) ([]NewsItem, error) {
	var doc sinaNewsResponse
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("collector: parse sina news: %w", err)
	}
	if doc.Result.Status.Code != 0 {
		return nil, fmt.Errorf("collector: sina status %d %s", doc.Result.Status.Code, doc.Result.Status.Msg)
	}
	out := make([]NewsItem, 0, len(doc.Result.Data.Feed.List))
	for _, it := range doc.Result.Data.Feed.List {
		text := cleanHTMLText(it.RichText)
		if text == "" {
			continue
		}
		title, content := splitSinaText(text)
		itemURL := strings.TrimSpace(it.DocURL)
		if itemURL == "" {
			itemURL = sinaExtURL(it.Ext)
		}
		if itemURL == "" {
			continue
		}
		out = append(out, NewsItem{
			Source:      "sina_7x24",
			SourceID:    strconv.FormatInt(it.ID, 10),
			Title:       title,
			URL:         itemURL,
			PublishedAt: parseLocalNewsTime(it.CreateTime),
			Summary:     truncateRunes(content, 240),
			Content:     content,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

// sinaExtURL digs docurl out of the stringified ext JSON. It is empty when
// ext is malformed, which is fine: the top-level docurl is normally present.
func sinaExtURL(ext string) string {
	if strings.TrimSpace(ext) == "" {
		return ""
	}
	var m map[string]any
	if json.Unmarshal([]byte(ext), &m) != nil {
		return ""
	}
	for _, k := range []string{"docurl", "docUrl", "url"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

// splitSinaText turns "【标题】正文" into title and body. Without brackets it
// uses the first sentence as the title and the whole text as content.
func splitSinaText(text string) (string, string) {
	text = strings.TrimSpace(text)
	if rest := strings.TrimPrefix(text, "【"); rest != text {
		if end := strings.Index(rest, "】"); end > 0 {
			title := strings.TrimSpace(rest[:end])
			content := strings.TrimSpace(rest[end+len("】"):])
			if content == "" {
				content = title
			}
			return title, content
		}
	}
	title := text
	if i := strings.IndexAny(title, "。！？\n"); i > 0 {
		title = title[:i]
	}
	return truncateRunes(title, 80), text
}

// FetchCLSNews fetches the CLS telegraph roll. CLS requires a signature built
// from the sorted query string: md5(sha1(query).hexdigest()).
func FetchCLSNews(ctx context.Context, client *http.Client, limit int) ([]NewsItem, error) {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	q := strings.Join([]string{
		"app=CailianpressWeb",
		"category=",
		"last_time=",
		"os=web",
		"refresh_type=1",
		"rn=" + strconv.Itoa(limit),
		"sv=7.7.5",
	}, "&")
	sign := clsSign(q)
	u := "https://www.cls.cn/v1/roll/get_roll_list?" + q + "&sign=" + sign
	body, err := fetchNewsBody(ctx, client, u, "https://www.cls.cn/", 4<<20)
	if err != nil {
		return nil, err
	}
	return ParseCLSNews(body, limit)
}

func clsSign(query string) string {
	sum := sha1.Sum([]byte(query))
	return hex.EncodeToString(func() []byte {
		m := md5.Sum([]byte(hex.EncodeToString(sum[:])))
		return m[:]
	}())
}

type clsNewsResponse struct {
	Errno json.RawMessage `json:"errno"`
	Msg   string          `json:"msg"`
	Data  struct {
		RollData []struct {
			ID       int64  `json:"id"`
			Title    string `json:"title"`
			Content  string `json:"content"`
			Brief    string `json:"brief"`
			Ctime    int64  `json:"ctime"`
			ShareURL string `json:"shareurl"`
		} `json:"roll_data"`
	} `json:"data"`
}

// ParseCLSNews parses the CLS roll response.
func ParseCLSNews(body []byte, limit int) ([]NewsItem, error) {
	var doc clsNewsResponse
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, fmt.Errorf("collector: parse cls news: %w", err)
	}
	if code := rawInt(doc.Errno); code != 0 {
		return nil, fmt.Errorf("collector: cls errno %d %s", code, doc.Msg)
	}
	out := make([]NewsItem, 0, len(doc.Data.RollData))
	for _, it := range doc.Data.RollData {
		title := cleanHTMLText(it.Title)
		content := cleanHTMLText(firstNonEmpty(it.Content, it.Brief))
		if title == "" {
			title = truncateRunes(content, 80)
		}
		if title == "" {
			continue
		}
		itemURL := strings.TrimSpace(it.ShareURL)
		if itemURL == "" {
			itemURL = fmt.Sprintf("https://www.cls.cn/detail/%d", it.ID)
		}
		out = append(out, NewsItem{
			Source:      "cls_roll",
			SourceID:    strconv.FormatInt(it.ID, 10),
			Title:       title,
			URL:         itemURL,
			PublishedAt: time.Unix(it.Ctime, 0).Format(time.RFC3339),
			Summary:     truncateRunes(firstNonEmpty(content, it.Brief), 240),
			Content:     content,
		})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func rawInt(raw json.RawMessage) int {
	s := strings.Trim(strings.TrimSpace(string(raw)), `"`)
	n, _ := strconv.Atoi(s)
	return n
}

func fetchNewsBody(ctx context.Context, client *http.Client, rawURL, referer string, limit int64) ([]byte, error) {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0 Safari/537.36")
	req.Header.Set("Accept", "application/json, application/xml, text/xml, */*")
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("collector: news request: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("collector: news status %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, limit))
}

var htmlTagRe = regexp.MustCompile(`<[^>]+>`)

func cleanHTMLText(s string) string {
	s = htmlTagRe.ReplaceAllString(s, " ")
	s = strings.ReplaceAll(s, "&nbsp;", " ")
	s = strings.ReplaceAll(s, "&amp;", "&")
	s = strings.ReplaceAll(s, "&lt;", "<")
	s = strings.ReplaceAll(s, "&gt;", ">")
	s = strings.ReplaceAll(s, "&quot;", `"`)
	s = strings.ReplaceAll(s, "&#39;", "'")
	return strings.Join(strings.Fields(s), " ")
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if max <= 0 || len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "…"
}

func parseLocalNewsTime(s string) string {
	s = strings.TrimSpace(s)
	loc := time.FixedZone("CST", 8*3600)
	for _, layout := range []string{"2006-01-02 15:04:05", "2006-01-02 15:04", time.RFC3339} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return t.Format(time.RFC3339)
		}
	}
	return s
}

func normalizeNewsTime(s string) string {
	s = strings.TrimSpace(s)
	for _, layout := range []string{time.RFC1123Z, time.RFC1123, "Mon, 02 Jan 2006 15:04:05 -0700", time.RFC3339} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.Format(time.RFC3339)
		}
	}
	return s
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// NormalizeNewsURL canonicalizes URLs for dedup. It drops fragments and
// common tracking parameters but keeps the path, since news URLs are unique
// at the path level.
func NormalizeNewsURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return strings.TrimSpace(raw)
	}
	q := u.Query()
	for _, key := range []string{"utm_source", "utm_medium", "utm_campaign", "utm_term", "utm_content", "spm", "from"} {
		q.Del(key)
	}
	u.RawQuery = q.Encode()
	u.Fragment = ""
	return u.String()
}
