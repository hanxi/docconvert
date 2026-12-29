package docconvert

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hanxi/docconvert/internal/odf"
)

// ODF stores dates as ISO text and formula operands as day offsets, relative
// to the workbook's null date. UTC keeps the result independent of host DST.
func odsEpoch(b *odsBook) time.Time {
	if b != nil && !b.epoch.IsZero() {
		return b.epoch
	}
	if b != nil && b.Document != nil {
		n := b.Body.Child("table:calculation-settings").Child("table:null-date")
		if d, err := time.Parse(time.DateOnly, n.Get("table:date-value")); err == nil {
			return d
		}
	}
	return time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)
}

func (s *odsSheet) parseDate(c *odsCell) {
	var serial float64
	switch c.node.Get("office:value-type") {
	case "date":
		var d time.Time
		var err error
		for _, pattern := range []string{time.DateOnly, "2006-01-02T15:04:05", time.RFC3339Nano} {
			if d, err = time.Parse(pattern, c.raw); err == nil {
				break
			}
		}
		if err != nil {
			return
		}
		serial = float64(d.Unix()-odsEpoch(s.bookODF).Unix()) / 86400
	case "time":
		raw, ok := strings.CutPrefix(c.raw, "PT")
		if !ok {
			return
		}
		d, err := time.ParseDuration(strings.ToLower(raw))
		if err != nil {
			return
		}
		serial = d.Hours() / 24
	default:
		return
	}
	if c.text == "" && s.bookODF.Named("table-cell", c.style)["style:data-style-name"] == "" {
		c.text = c.raw
	}
	c.raw = strconv.FormatFloat(serial, 'g', 16, 64)
	c.numeric = true
}

func (s *odsSheet) formatDate(style *odf.Node, serial float64) string {
	if math.Abs(serial) > 4e6 {
		return ""
	}
	days := math.Floor(serial)
	secs := int64(math.Round((serial - days) * 86400))
	d := odsEpoch(s.bookODF).AddDate(0, 0, int(days)).Add(time.Duration(secs) * time.Second)
	halfDay := style.Child("number:am-pm") != nil
	var out strings.Builder
	for _, item := range style.Children {
		s.bookODF.work--
		if s.bookODF.work < 0 || out.Len() > 65536 {
			s.bookODF.work = -1
			return ""
		}
		long := item.Get("number:style") == "long"
		format := func(longForm, shortForm string) {
			if long {
				out.WriteString(d.Format(longForm))
			} else {
				out.WriteString(d.Format(shortForm))
			}
		}
		num := func(v int) {
			if long {
				fmt.Fprintf(&out, "%02d", v)
			} else {
				out.WriteString(strconv.Itoa(v))
			}
		}
		switch item.Name {
		case "number:text":
			out.WriteString(item.Text())
		case "number:year":
			format("2006", "06")
		case "number:month":
			if item.Get("number:textual") == "true" {
				format("January", "Jan")
			} else {
				num(int(d.Month()))
			}
		case "number:day":
			num(d.Day())
		case "number:day-of-week":
			format("Monday", "Mon")
		case "number:week-of-year":
			_, week := d.ISOWeek()
			num(week)
		case "number:hours":
			switch {
			case halfDay:
				num((d.Hour()+11)%12 + 1)
			case style.Get("number:truncate-on-overflow") == "false":
				num(int(days)*24 + d.Hour())
			default:
				num(d.Hour())
			}
		case "number:minutes":
			num(d.Minute())
		case "number:seconds":
			num(d.Second())
		case "number:am-pm":
			out.WriteString(d.Format("PM"))
		}
	}
	return out.String()
}
