package playback

import (
	"context"
	"strconv"

	"github.com/adelylria/animenow/backend/catalog"
	"github.com/adelylria/animenow/backend/providerhttp"
	jkcatalog "github.com/adelylria/animenow/backend/providers/jkanime/catalog"
	"github.com/adelylria/animenow/backend/providers/jkanime/site"
)

func chapterPage(number int) int { return (number-1)/site.ChapterPageSize + 1 }

func (f chapterForm) scopedPage(ctx context.Context, client *providerhttp.Client, page int) (chapterIndex, error) {
	if page > chapterPage(f.Episodes.Count()) {
		return chapterIndex{}, catalog.ErrInvalidInput
	}
	rows, err := f.scopedRows(ctx, client)
	if err != nil {
		return chapterIndex{}, err
	}
	total := len(rows)
	last := max(1, chapterPage(total))
	if page > last {
		return chapterIndex{}, catalog.ErrInvalidInput
	}
	firstRow := (page - 1) * site.ChapterPageSize
	return chapterIndex{
		Page: page, Last: last, PerPage: site.ChapterPageSize, Total: &total,
		Data: rows[firstRow:min(total, firstRow+site.ChapterPageSize)], scopedRows: rows,
	}, nil
}

func (f chapterForm) scopedRows(ctx context.Context, client *providerhttp.Client) ([]chapterRow, error) {
	span := f.Episodes
	firstPage, lastPage := chapterPage(span.First), chapterPage(span.Last)
	chapters := scopedChapters{
		span: span, rows: make([]chapterRow, span.Count()),
		startsHere: firstPage == 1, ordered: true,
	}
	for page := firstPage; page <= lastPage; page++ {
		data, err := f.rawPage(ctx, client, page)
		if err != nil {
			return nil, err
		}
		if !data.validTotals() || page > data.Last || (data.Last > 1 && data.PerPage != site.ChapterPageSize) {
			return nil, providerhttp.ErrUnavailable
		}
		chapters.addRows(data.Data)
		if page == data.Last {
			chapters.endsHere = true
			break
		}
	}
	return chapters.result()
}

type scopedChapters struct {
	span                          jkcatalog.EpisodeRange
	rows                          []chapterRow
	startsHere, endsHere, ordered bool
	previous                      int
}

func (c *scopedChapters) addRows(rows []chapterRow) {
	for _, row := range rows {
		number, err := strconv.Atoi(row.Number.String())
		if err != nil || number <= 0 || !catalog.ValidID(row.ID.String()) {
			continue
		}
		c.startsHere = c.startsHere || number <= c.span.First
		c.endsHere = c.endsHere || number >= c.span.Last
		c.ordered = c.ordered && c.previous <= number
		c.previous = number
		if c.span.Contains(number) && c.rows[number-c.span.First].ID == "" {
			c.rows[number-c.span.First] = row
		}
	}
}

func (c *scopedChapters) result() ([]chapterRow, error) {
	present := c.rows[:0]
	for _, row := range c.rows {
		if row.ID != "" {
			present = append(present, row)
		}
	}
	// A gap is meaningful only if the pages cover both ends of the interval.
	// A change to the numbering must not be reported as a confirmed zero.
	if len(present) < c.span.Count() && (!c.startsHere || !c.endsHere || !c.ordered) {
		return nil, providerhttp.ErrUnavailable
	}
	return present, nil
}
