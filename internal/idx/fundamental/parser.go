package idx

import (
	"archive/zip"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
)

const defaultTaxonomyDir = "taxonomy"

// IDX linkbase report code -> category
var codeToCategory = map[string]string{
	"1000000": "dei",
	"1210000": "balance_sheet",
	"1321000": "income_statement", // profit/loss + comprehensive income
	"1410000": "equity_changes",
	"1510000": "cash_flow",
}

var ignoredTags = map[string]bool{
	"context":     true,
	"unit":        true,
	"schemaRef":   true,
	"linkbaseRef": true,
	"roleRef":     true,
	"arcroleRef":  true,
	"annotation":  true,
	"schema":      true,
}

var (
	preCodeRe  = regexp.MustCompile(`-PRE-(\d+)-`)
	numericRe  = regexp.MustCompile(`^[+-]?(\d+(\.\d*)?|\.\d+)([eE][+-]?\d+)?$`)
	httpClient = &http.Client{Timeout: 60 * time.Second}
)

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func attr(attrs []xml.Attr, local string) string {
	for _, a := range attrs {
		if a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// readText consumes tokens until the end of the current element.
// deep=false: only direct character data (like ElementTree's .text).
// deep=true : character data at any depth (used for typedMember).
func readText(d *xml.Decoder, deep bool) (string, error) {
	var sb strings.Builder
	depth := 1
	for {
		tok, err := d.Token()
		if err != nil {
			return "", err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			depth++
		case xml.EndElement:
			depth--
			if depth == 0 {
				return sb.String(), nil
			}
		case xml.CharData:
			if deep || depth == 1 {
				sb.Write(t)
			}
		}
	}
}

func findMember(files []*zip.File, suffixes, names []string) *zip.File {
	for _, f := range files {
		base := strings.ToLower(path.Base(f.Name))
		for _, n := range names {
			if base == n {
				return f
			}
		}
		for _, s := range suffixes {
			if strings.HasSuffix(base, s) {
				return f
			}
		}
	}
	return nil
}

func parseDate(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if len(s) > 10 {
		s = s[:10]
	}
	return time.Parse(dateLayout, s)
}

// ---------------------------------------------------------------------------
// Concept map (concept -> statements, from IDX presentation linkbases)
// ---------------------------------------------------------------------------

type linkbaseRef struct{ href, role string }

func readLinkbaseRefs(r io.Reader) ([]linkbaseRef, error) {
	var refs []linkbaseRef
	d := xml.NewDecoder(r)
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if se, ok := tok.(xml.StartElement); ok && se.Name.Local == "linkbaseRef" {
			refs = append(refs, linkbaseRef{
				href: attr(se.Attr, "href"),
				role: attr(se.Attr, "role"),
			})
		}
	}
	return refs, nil
}

// presentationURLs returns report code -> presentation linkbase URL.
func presentationURLs(refs []linkbaseRef) map[string]string {
	urls := map[string]string{}
	for _, r := range refs {
		if !strings.HasSuffix(r.role, "presentationLinkbaseRef") {
			continue
		}
		m := preCodeRe.FindStringSubmatch(r.href)
		if m == nil {
			continue
		}
		if _, ok := codeToCategory[m[1]]; ok {
			urls[m[1]] = r.href
		}
	}
	return urls
}

// BytesFetcher downloads a URL through an already-verified browser session
// (downloader.CookieFetcher implements it).
type BytesFetcher interface {
	FetchBytes(ctx context.Context, url string) ([]byte, error)
}

func writeFileAtomic(p string, data []byte) error {
	tmp := p + ".part"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// download saves a linkbase into dir (skips it if the file already exists).
// If the download is blocked, put the *-PRE-*.xml files into dir by hand.
func download(ctx context.Context, dir, url string, fetcher BytesFetcher) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(dir, path.Base(url))
	if _, err := os.Stat(p); err == nil {
		return p, nil
	}

	slog.Info("downloading linkbase", "url", url)
	if fetcher != nil {
		// Through the browser-verified session: plain HTTP gets 403 from Cloudflare.
		body, err := fetcher.FetchBytes(ctx, url)
		if err != nil {
			return "", fmt.Errorf("download %s: %w", url, err)
		}
		return p, writeFileAtomic(p, body)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/122.0.0.0 Safari/537.36")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: HTTP %d (place the file in %s manually)", url, resp.StatusCode, dir)
	}

	tmp := p + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	_, copyErr := io.Copy(out, resp.Body)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(tmp)
		return "", errors.Join(copyErr, closeErr)
	}
	if err := os.Rename(tmp, p); err != nil {
		return "", err
	}
	return p, nil
}

// addLocs reads every <loc> of a linkbase and tags its concept with category.
func addLocs(r io.Reader, category string, conceptMap map[string][]string) error {
	d := xml.NewDecoder(r)
	for {
		tok, err := d.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		se, ok := tok.(xml.StartElement)
		if !ok || se.Name.Local != "loc" {
			continue
		}
		href := attr(se.Attr, "href")
		// e.g. ...#idx-cor_Assets -> idx-cor_Assets -> Assets
		conceptID := href[strings.LastIndex(href, "#")+1:]
		concept := conceptID
		if i := strings.Index(conceptID, "_"); i >= 0 {
			concept = conceptID[i+1:]
		}
		if !contains(conceptMap[concept], category) {
			conceptMap[concept] = append(conceptMap[concept], category)
		}
	}
}

func buildConceptMap(ctx context.Context, dir string, urls map[string]string, fetcher BytesFetcher) (map[string][]string, error) {
	// Fixed order so the result is deterministic between runs.
	codes := make([]string, 0, len(urls))
	for c := range urls {
		codes = append(codes, c)
	}
	sort.Strings(codes)

	conceptMap := map[string][]string{}
	for _, code := range codes {
		p, err := download(ctx, dir, urls[code], fetcher)
		if err != nil {
			return nil, err
		}
		f, err := os.Open(p)
		if err != nil {
			return nil, err
		}
		err = addLocs(f, codeToCategory[code], conceptMap)
		f.Close()
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", p, err)
		}
	}
	return conceptMap, nil
}

// conceptMapFromTaxonomyZips builds the concept map from the official IDX
// taxonomy ZIP(s) placed in dir. No network needed. Empty map if no ZIP matched.
func conceptMapFromTaxonomyZips(dir string) (map[string][]string, error) {
	zips, err := filepath.Glob(filepath.Join(dir, "*.zip"))
	if err != nil {
		return nil, err
	}
	sort.Strings(zips)

	m := map[string][]string{}
	for _, zp := range zips {
		if err := addLocsFromZip(zp, m); err != nil {
			return nil, err
		}
	}
	return m, nil
}

func addLocsFromZip(zipPath string, m map[string][]string) error {
	z, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", zipPath, err)
	}
	defer z.Close()

	// Fixed order so the result is deterministic between runs.
	files := append([]*zip.File(nil), z.File...)
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })

	for _, f := range files {
		base := path.Base(f.Name)
		if !strings.HasSuffix(strings.ToLower(base), ".xml") {
			continue
		}
		match := preCodeRe.FindStringSubmatch(base)
		if match == nil {
			continue
		}
		category, ok := codeToCategory[match[1]]
		if !ok {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = addLocs(rc, category, m)
		rc.Close()
		if err != nil {
			return fmt.Errorf("read %s: %w", f.Name, err)
		}
	}
	return nil
}

func saveConceptMap(dir, mapFile string, m map[string][]string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(m, "", " ")
	if err != nil {
		return err
	}
	return writeFileAtomic(mapFile, b)
}

// loadConceptMap returns the cached concept_map.json if present. Otherwise it
// reads Taxonomy.xsd from the given ZIP, fetches the linkbases and caches the result.
func loadConceptMap(ctx context.Context, dir string, zr *zip.Reader, fetcher BytesFetcher) (map[string][]string, error) {
	mapFile := filepath.Join(dir, "concept_map.json")
	if b, err := os.ReadFile(mapFile); err == nil {
		m := map[string][]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("read %s: %w", mapFile, err)
		}
		return m, nil
	}

	// 1. Official taxonomy ZIP placed in dir: no network, no Cloudflare.
	fromZip, err := conceptMapFromTaxonomyZips(dir)
	if err != nil {
		return nil, err
	}
	if len(fromZip) > 0 {
		if err := saveConceptMap(dir, mapFile, fromZip); err != nil {
			return nil, err
		}
		slog.Info("concept map built from taxonomy zip", "concepts", len(fromZip), "dir", dir)
		return fromZip, nil
	}
	slog.Warn("no usable taxonomy zip in dir, falling back to downloading linkbases", "dir", dir)

	// 2. Fallback: read Taxonomy.xsd from the filing and download the linkbases.
	xsd := findMember(zr.File, []string{".xsd"}, []string{"taxonomy.xsd"})
	if xsd == nil {
		return nil, fmt.Errorf("%w: taxonomy.xsd not found in ZIP", os.ErrNotExist)
	}
	rc, err := xsd.Open()
	if err != nil {
		return nil, err
	}
	refs, err := readLinkbaseRefs(rc)
	rc.Close()
	if err != nil {
		return nil, err
	}

	m, err := buildConceptMap(ctx, dir, presentationURLs(refs), fetcher)
	if err != nil {
		return nil, err
	}

	if err := saveConceptMap(dir, mapFile, m); err != nil {
		return nil, err
	}
	slog.Info("concept map built", "concepts", len(m), "file", mapFile)
	return m, nil
}

// ---------------------------------------------------------------------------
// Classification
// ---------------------------------------------------------------------------

func classifyStatement(concept, periodType string, conceptMap map[string][]string, hasDimension bool) string {
	cats := conceptMap[concept]

	// General company info (DEI)
	lower := strings.ToLower(concept)
	if contains(cats, "dei") ||
		strings.HasPrefix(lower, "entity") ||
		strings.HasPrefix(lower, "document") ||
		strings.HasPrefix(lower, "namaperusahaan") {
		return "other_or_dei"
	}

	// Not in the 5 main statements: notes (16xxxxx) or custom concepts
	// Concepts without a statement mapping are kept separately as unmapped.
	// Dimensional and breakdown concepts are classified as notes instead.
	// Keep this legacy category for notes and custom concepts without a statement mapping.
	// It remains stored in the database because existing filings use this label.
	if len(cats) == 0 {
		return "notes_or_unmapped"
	}

	// Dimensional facts: equity changes, otherwise note breakdowns
	if hasDimension {
		if contains(cats, "equity_changes") {
			return "equity_changes"
		}
		return "notes_breakdown"
	}

	var order []string
	switch periodType {
	case "instant":
		order = []string{"balance_sheet", "cash_flow", "equity_changes"}
	case "duration":
		order = []string{"income_statement", "cash_flow", "equity_changes"}
	default:
		return "other_or_dei"
	}
	for _, c := range order {
		if contains(cats, c) {
			return c
		}
	}
	return cats[0]
}

// ---------------------------------------------------------------------------
// Instance parsing
// ---------------------------------------------------------------------------

type contextInfo struct {
	periodType string // "instant" | "duration" | ""
	instant    string
	startDate  string
	endDate    string
	dimensions []string
}

type rawFact struct {
	namespace  string
	concept    string
	value      string
	contextRef string
	unitRef    string
}

func parseContext(d *xml.Decoder, start xml.StartElement) (string, *contextInfo, error) {
	id := attr(start.Attr, "id")
	info := &contextInfo{}

	for {
		tok, err := d.Token()
		if err != nil {
			return "", nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "instant", "startDate", "endDate":
				txt, err := readText(d, false)
				if err != nil {
					return "", nil, err
				}
				txt = strings.TrimSpace(txt)
				switch t.Name.Local {
				case "instant":
					info.instant = txt
				case "startDate":
					info.startDate = txt
				case "endDate":
					info.endDate = txt
				}
			case "explicitMember", "typedMember":
				axis := attr(t.Attr, "dimension")
				// typedMember wraps the value in a child element, so read deep.
				txt, err := readText(d, t.Name.Local == "typedMember")
				if err != nil {
					return "", nil, err
				}
				info.dimensions = append(info.dimensions,
					fmt.Sprintf("%s=%s", axis, strings.TrimSpace(txt)))
			}
		case xml.EndElement:
			if t.Name.Local == "context" {
				switch {
				case info.instant != "":
					info.periodType = "instant"
				case info.startDate != "" && info.endDate != "":
					info.periodType = "duration"
				}
				return id, info, nil
			}
		}
	}
}

func parseInstance(r io.Reader) (map[string]*contextInfo, []rawFact, error) {
	d := xml.NewDecoder(r)
	contexts := map[string]*contextInfo{}
	var facts []rawFact

	// Find the root element.
	for {
		tok, err := d.Token()
		if err != nil {
			return nil, nil, fmt.Errorf("no root element: %w", err)
		}
		if _, ok := tok.(xml.StartElement); ok {
			break
		}
	}

	// Iterate over direct children of the root.
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, err
		}

		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local

			if name == "context" {
				id, info, err := parseContext(d, t)
				if err != nil {
					return nil, nil, err
				}
				contexts[id] = info
				continue
			}
			if ignoredTags[name] {
				if err := d.Skip(); err != nil {
					return nil, nil, err
				}
				continue
			}

			txt, err := readText(d, false)
			if err != nil {
				return nil, nil, err
			}
			txt = strings.TrimSpace(txt)
			if txt == "" {
				continue
			}
			facts = append(facts, rawFact{
				namespace:  t.Name.Space,
				concept:    name,
				value:      txt,
				contextRef: attr(t.Attr, "contextRef"),
				unitRef:    attr(t.Attr, "unitRef"),
			})
		case xml.EndElement:
			// End of the root element.
			return contexts, facts, nil
		}
	}
	return contexts, facts, nil
}

// ---------------------------------------------------------------------------
// Raw facts -> typed facts
// ---------------------------------------------------------------------------

type ctxPeriod struct {
	typ        string
	start, end time.Time
	dims       string
	ok         bool
}

func toCtxPeriod(c *contextInfo) ctxPeriod {
	if c == nil {
		return ctxPeriod{}
	}
	p := ctxPeriod{typ: c.periodType, dims: strings.Join(c.dimensions, " | ")}
	var err error
	switch c.periodType {
	case "instant":
		p.end, err = parseDate(c.instant)
	case "duration":
		if p.start, err = parseDate(c.startDate); err == nil {
			p.end, err = parseDate(c.endDate)
		}
	default:
		return ctxPeriod{}
	}
	if err != nil {
		return ctxPeriod{}
	}
	p.ok = true
	return p
}

func buildFacts(raw []rawFact, contexts map[string]*contextInfo, conceptMap map[string][]string) ([]Fact, int) {
	cache := make(map[string]ctxPeriod, len(contexts))
	periodOf := func(id string) ctxPeriod {
		if p, ok := cache[id]; ok {
			return p
		}
		p := toCtxPeriod(contexts[id])
		cache[id] = p
		return p
	}

	facts := make([]Fact, 0, len(raw))
	skipped := 0
	for _, f := range raw {
		p := periodOf(f.contextRef)
		if !p.ok {
			skipped++ // no usable period: cannot be stored (period_id is required)
			continue
		}

		fact := Fact{
			Category:   classifyStatement(f.concept, p.typ, conceptMap, p.dims != ""),
			Namespace:  f.namespace,
			Concept:    f.concept,
			Unit:       f.unitRef,
			PeriodType: p.typ,
			Start:      p.start,
			End:        p.end,
			Dimension:  p.dims,
		}
		// Numeric facts always carry a unit; everything else is text.
		if f.unitRef != "" && numericRe.MatchString(f.value) {
			fact.ValueNumeric = f.value
		} else {
			fact.ValueText = f.value
		}
		facts = append(facts, fact)
	}
	return facts, skipped
}

func deiValue(raw []rawFact, concept string) string {
	for _, f := range raw {
		if f.concept == concept {
			return f.value
		}
	}
	return ""
}

// filingPeriodEnd: the date of the EntityCode/EntityName fact is the reporting
// date. Fallback: the latest date used by any context.
func filingPeriodEnd(raw []rawFact, contexts map[string]*contextInfo) (time.Time, error) {
	for _, want := range []string{"EntityCode", "EntityName"} {
		for _, f := range raw {
			if f.concept != want {
				continue
			}
			if c := contexts[f.contextRef]; c != nil && c.periodType == "instant" {
				if t, err := parseDate(c.instant); err == nil {
					return t, nil
				}
			}
		}
	}

	var latest time.Time
	for _, c := range contexts {
		d := c.endDate
		if c.periodType == "instant" {
			d = c.instant
		}
		if t, err := parseDate(d); err == nil && t.After(latest) {
			latest = t
		}
	}
	if latest.IsZero() {
		return time.Time{}, errors.New("cannot determine the reporting date of the filing")
	}
	return latest, nil
}

// ReportTypeFromIDX maps the IDX folder name to the report_type column.
func ReportTypeFromIDX(period string) (string, error) {
	switch strings.ToUpper(strings.TrimSpace(period)) {
	case "TW1":
		return "Q1", nil
	case "TW2":
		return "H1", nil
	case "TW3":
		return "9M", nil
	case "AUDIT":
		return "FY", nil
	}
	return "", fmt.Errorf("unknown IDX period %q", period)
}

// ---------------------------------------------------------------------------
// Importer: ZIP -> parse -> database
// ---------------------------------------------------------------------------

// Importer is safe for concurrent use: the concept map is built once and is
// read-only afterwards, and the Repository handles its own locking.
type Importer struct {
	repo        *Repository
	taxonomyDir string
	fetcher     BytesFetcher // downloads taxonomy files via the browser-verified session

	mu         sync.Mutex
	conceptMap map[string][]string
}

// NewImporter: taxonomyDir holds concept_map.json and the linkbases ("" = "taxonomy").
// fetcher is used to download missing linkbases; pass the CookieFetcher (nil = plain HTTP).
func NewImporter(repo *Repository, taxonomyDir string, fetcher BytesFetcher) *Importer {
	if taxonomyDir == "" {
		taxonomyDir = defaultTaxonomyDir
	}
	return &Importer{repo: repo, taxonomyDir: taxonomyDir, fetcher: fetcher}
}

// ensureConceptMap loads (or builds) the map once; other workers wait for it.
func (im *Importer) ensureConceptMap(ctx context.Context, zr *zip.Reader) (map[string][]string, error) {
	im.mu.Lock()
	defer im.mu.Unlock()
	if im.conceptMap != nil {
		return im.conceptMap, nil
	}
	m, err := loadConceptMap(ctx, im.taxonomyDir, zr, im.fetcher)
	if err != nil {
		return nil, err
	}
	im.conceptMap = m
	return m, nil
}

// Import parses one IDX instance ZIP and stores it in the database.
func (im *Importer) Import(ctx context.Context, zr *zip.Reader, meta FilingMeta) (*SaveResult, error) {
	meta.EntityCode = strings.ToUpper(strings.TrimSpace(meta.EntityCode))
	if meta.EntityCode == "" || meta.FiscalYear == 0 || meta.ReportType == "" {
		return nil, errors.New("FilingMeta needs EntityCode, FiscalYear and ReportType")
	}

	member := findMember(zr.File, []string{".xbrl"}, []string{"instance.xml"})
	if member == nil {
		return nil, fmt.Errorf("%w: instance.xbrl not found in ZIP", os.ErrNotExist)
	}
	rc, err := member.Open()
	if err != nil {
		return nil, err
	}
	contexts, raw, err := parseInstance(rc)
	rc.Close()
	if err != nil {
		return nil, fmt.Errorf("parse instance: %w", err)
	}

	conceptMap, err := im.ensureConceptMap(ctx, zr)
	if err != nil {
		return nil, fmt.Errorf("concept map: %w", err)
	}

	// Guard against a wrong URL/ticker ending up under the wrong entity.
	if code := deiValue(raw, "EntityCode"); code != "" && !strings.EqualFold(code, meta.EntityCode) {
		return nil, fmt.Errorf("entity code mismatch: filing says %q, expected %q", code, meta.EntityCode)
	}
	entityName := deiValue(raw, "EntityName")
	if entityName == "" {
		entityName = meta.EntityCode
	}

	periodEnd, err := filingPeriodEnd(raw, contexts)
	if err != nil {
		return nil, err
	}

	facts, skipped := buildFacts(raw, contexts, conceptMap)

	res, err := im.repo.SaveFiling(ctx, meta, entityName, periodEnd, facts)
	if err != nil {
		return nil, err
	}
	res.Skipped = skipped

	slog.Info("filing imported",
		"code", meta.EntityCode, "year", meta.FiscalYear, "type", meta.ReportType,
		"period_end", periodEnd.Format(dateLayout),
		"inserted", res.Inserted, "duplicates", res.Duplicates, "skipped", res.Skipped,
		"by_category", res.ByCategory)
	return res, nil
}
