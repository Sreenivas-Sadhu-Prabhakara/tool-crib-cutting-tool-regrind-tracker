package crib

import (
	"errors"
	"fmt"
	"strings"
)

// The kinds of entry the log takes.
const (
	KindCurrency   = "currency"    // the one currency every amount is in
	KindItem       = "item"        // a tool type, new or changed
	KindOperator   = "operator"    // a person tools are issued to, new or changed
	KindReceive    = "receive"     // tools bought, or already on the shelf on day one
	KindOrder      = "order"       // pieces ordered from a supplier
	KindCloseOrder = "close-order" // ordered pieces that will not come
	KindIssue      = "issue"
	KindReturn     = "return"
	KindRegrindOut = "regrind-out"
	KindRegrindIn  = "regrind-in"
	KindWriteOff   = "write-off" // scrapped or lost while not with an operator
	KindFound      = "found"     // a numbered tool that was lost
	KindCount      = "count"     // a physical count of a counted tool
)

// Results an operator's return, a regrind or a write-off can have.
const (
	Sharp    = "sharp"
	Dull     = "dull"
	Broken   = "broken"
	Lost     = "lost"
	Scrapped = "scrapped"
	Reground = "reground"
	Rejected = "rejected"
)

// Entry is one line of the log. Lines are never changed or removed. A mistake
// is put right by a later line whose Corrects names the first one: it is then
// replayed in the first one's place, or skipped if Void.
type Entry struct {
	Seq  int    `json:"seq"`
	At   string `json:"at"`   // when it was typed in, set by the tool
	On   string `json:"on"`   // when it happened, as the user says
	Kind string `json:"kind"` //

	Corrects int    `json:"corrects,omitempty"`
	Void     bool   `json:"void,omitempty"`
	Reason   string `json:"reason,omitempty"`

	Currency string   `json:"currency,omitempty"`
	Def      *ItemDef `json:"def,omitempty"`
	Person   *Person  `json:"person,omitempty"`

	Item     int      `json:"item,omitempty"`
	Operator int      `json:"operator,omitempty"`
	Issue    int      `json:"issue,omitempty"`
	Unit     string   `json:"unit,omitempty"`
	Units    []string `json:"units,omitempty"`
	Qty      int      `json:"qty,omitempty"`

	Price       *Money `json:"price,omitempty"` // for ONE piece
	FromOrder   bool   `json:"fromOrder,omitempty"`
	Prior       int    `json:"prior,omitempty"` // regrinds a tool had before it entered this log
	PartUsed    bool   `json:"partUsed,omitempty"`
	Job         string `json:"job,omitempty"`
	Vendor      string `json:"vendor,omitempty"`
	Result      string `json:"result,omitempty"`
	Cost        *Money `json:"cost,omitempty"` // of one regrind
	Size        *Size  `json:"size,omitempty"`
	Back        *Back  `json:"back,omitempty"`
	Counted     *int   `json:"counted,omitempty"`
	CountedPart *int   `json:"countedPart,omitempty"`
	Note        string `json:"note,omitempty"`
}

// ItemDef describes a tool type. A numbered type is tracked tool by tool and
// can be reground; a counted type (inserts, small drills) is tracked by quantity.
type ItemDef struct {
	Code        string `json:"code"`
	Name        string `json:"name"`
	Numbered    bool   `json:"numbered"`
	Edges       int    `json:"edges"`       // usable edges on one counted piece
	Min         *int   `json:"min"`         // reorder when at or below; nil = not decided
	OrderTo     *int   `json:"orderTo"`     // buy back up to this many
	MaxRegrinds int    `json:"maxRegrinds"` // numbered only
	Measure     string `json:"measure"`     // what a regrind takes off: diameter, length or ""
	NewSize     *Size  `json:"newSize"`
	MinSize     *Size  `json:"minSize"`
	Dropped     bool   `json:"dropped"` // no longer stocked: no reorder alert
}

// Person is someone tools are issued to.
type Person struct {
	Name string `json:"name"`
	Left bool   `json:"left"`
}

// Back is what came back from an issue of counted pieces.
type Back struct {
	Unused int  `json:"unused"` // as they went out
	Part   int  `json:"part"`   // some edges used, some left
	Spent  int  `json:"spent"`  // finished, for scrap
	Lost   int  `json:"lost"`
	Edges  *int `json:"edges"` // edges really used, over Part and Spent together
}

func (d *ItemDef) check() error {
	d.Code, d.Name = strings.TrimSpace(d.Code), strings.TrimSpace(d.Name)
	switch {
	case d.Code == "" || len(d.Code) > 40:
		return errors.New("give the tool type a code of 1 to 40 characters")
	case len(d.Name) > 120:
		return errors.New("the description is over 120 characters")
	case (d.Min == nil) != (d.OrderTo == nil):
		return errors.New("fill in both the minimum and the order-up-to level, or neither")
	case d.Min != nil && (*d.Min < 0 || *d.OrderTo <= *d.Min || *d.OrderTo > maxQty):
		return errors.New("the order-up-to level must be more than the minimum")
	}
	if !d.Numbered {
		if d.Edges < 1 || d.Edges > 100 {
			return errors.New("say how many usable cutting edges one piece has, 1 to 100")
		}
		if d.MaxRegrinds != 0 || d.Measure != "" || d.NewSize != nil || d.MinSize != nil {
			return errors.New("only a numbered tool can be reground")
		}
		return nil
	}
	d.Edges = 1
	if d.MaxRegrinds < 0 || d.MaxRegrinds > 100 {
		return errors.New("the regrind limit must be 0 to 100")
	}
	switch d.Measure {
	case "":
		if d.NewSize != nil || d.MinSize != nil {
			return errors.New("choose what a regrind takes off, diameter or length, or leave the sizes blank")
		}
	case "diameter", "length":
		if d.NewSize == nil || d.MinSize == nil || *d.MinSize >= *d.NewSize {
			return fmt.Errorf("give the new %s and a smaller limit below which the tool is not used", d.Measure)
		}
	default:
		return fmt.Errorf("a regrind takes off diameter or length, not %q", d.Measure)
	}
	return nil
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

func pieces(n int) string { return plural(n, "piece", "pieces") }

// Describe puts an entry in words, for the history page and the CSV.
func (s *State) Describe(e Entry) string {
	if e.Void {
		return fmt.Sprintf("Cancels #%d", e.Corrects)
	}
	var parts []string
	add := func(format string, args ...any) { parts = append(parts, fmt.Sprintf(format, args...)) }
	sym := s.Currency
	switch e.Kind {
	case KindCurrency:
		add("All amounts are in %s", e.Currency)
	case KindItem:
		d := e.Def
		if e.Item == 0 {
			add("New tool type %s", strings.TrimSpace(d.Code+" "+d.Name))
		} else {
			add("Tool type changed: %s", strings.TrimSpace(d.Code+" "+d.Name))
		}
		if d.Numbered {
			add("numbered, up to %s", plural(d.MaxRegrinds, "regrind", "regrinds"))
			if d.Measure != "" {
				add("%s %s mm new, limit %s mm", d.Measure, d.NewSize, d.MinSize)
			}
		} else {
			add("counted, %s a piece", plural(d.Edges, "edge", "edges"))
		}
		if d.Min == nil {
			add("no minimum")
		} else {
			add("minimum %d, order up to %d", *d.Min, *d.OrderTo)
		}
		if d.Dropped {
			add("no longer stocked")
		}
	case KindOperator:
		state := "on the list"
		if e.Person.Left {
			state = "left"
		}
		add("%s: %s", e.Person.Name, state)
	case KindReceive:
		add("Received %d × %s at %s %s each", e.Qty, s.code(e.Item), sym, e.Price)
		if len(e.Units) > 0 {
			add("numbered %s", span(e.Units))
		}
		if e.Prior > 0 {
			add("already reground %s", plural(e.Prior, "time", "times"))
		}
		if e.Size != nil {
			add("now %s mm", e.Size)
		}
		if e.FromOrder {
			add("from the order")
		}
	case KindOrder:
		add("Ordered %d × %s", e.Qty, s.code(e.Item))
	case KindCloseOrder:
		add("%d × %s will not come from the order", e.Qty, s.code(e.Item))
	case KindIssue:
		what := e.Unit
		if what == "" {
			what = fmt.Sprintf("%d × %s", e.Qty, s.code(e.Item))
			if e.PartUsed {
				what += " part-used"
			}
		}
		add("Issued %s to %s", what, s.person(e.Operator))
	case KindReturn:
		what, who := "", ""
		if is := s.Issues[e.Issue]; is != nil {
			who = " by " + s.person(is.Operator)
			what = is.Unit
			if what == "" {
				what = s.code(is.Item)
			}
		}
		add("Return on issue #%d%s: %s", e.Issue, who, what)
		if b := e.Back; b != nil {
			add("%d unused, %d part-used, %d finished, %d lost", b.Unused, b.Part, b.Spent, b.Lost)
			if b.Edges != nil {
				add("%s used", plural(*b.Edges, "edge", "edges"))
			}
		} else {
			add("%s", e.Result)
		}
	case KindRegrindOut:
		add("Sent for regrind: %s", strings.Join(e.Units, ", "))
	case KindRegrindIn:
		add("Back from regrind: %s %s at %s %s", e.Unit, e.Result, sym, e.Cost)
		if e.Size != nil {
			add("now %s mm", e.Size)
		}
	case KindWriteOff:
		what := e.Unit
		if what == "" {
			what = fmt.Sprintf("%d × %s", e.Qty, s.code(e.Item))
			if e.PartUsed {
				what += " part-used"
			}
		}
		add("Written off: %s %s", what, e.Result)
	case KindFound:
		add("Found: %s, %s", e.Unit, e.Result)
	case KindCount:
		add("Counted %s: %d unused", s.code(e.Item), *e.Counted)
		if e.CountedPart != nil {
			add("%d part-used", *e.CountedPart)
		}
	}
	for _, extra := range []struct{ label, text string }{{"job", e.Job}, {"by", e.Vendor}, {"note:", e.Note}} {
		if extra.text != "" {
			add("%s %s", extra.label, extra.text)
		}
	}
	return strings.Join(parts, "; ")
}

func span(units []string) string {
	if len(units) < 4 {
		return strings.Join(units, ", ")
	}
	return units[0] + " … " + units[len(units)-1]
}
