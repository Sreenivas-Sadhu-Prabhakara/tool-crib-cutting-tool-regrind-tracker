package crib

import (
	"fmt"
	"sort"
	"strings"
)

// StockRow is one tool type on the reorder board.
type StockRow struct {
	Item     int     `json:"item"`
	Def      ItemDef `json:"def"`
	Ready    int     `json:"ready"` // can be issued now, unused or freshly ground
	Part     int     `json:"part"`
	Out      int     `json:"out"`
	OutPart  int     `json:"outPart"` // of Out, how many went out part-used
	Dull     int     `json:"dull"`    // here, can be reground
	Dead     int     `json:"dead"`    // here, worn out or too small: scrap
	Grinding int     `json:"grinding"`
	OnOrder  int     `json:"onOrder"`

	Status  string `json:"status"` // reorder, chase, ok, no-minimum, dropped
	Suggest int    `json:"suggest"`
	Why     string `json:"why"`
}

var stockRank = map[string]int{"reorder": 0, "chase": 1, "no-minimum": 2, "ok": 3, "dropped": 4}

// Stock is the reorder board, most urgent first. Only what can be issued now
// counts as ready. Tools at the grinder or on order hold back a second order
// but never hide an empty shelf; tools with operators count for nothing.
func (s *State) Stock() []StockRow {
	rows := []StockRow{}
	for _, it := range s.Items {
		r := StockRow{Item: it.ID, Def: it.Def, Ready: it.Ready, Part: it.Part, OnOrder: it.OnOrder}
		for _, u := range s.Units {
			if u.Item != it {
				continue
			}
			switch {
			case u.Status == StatusReady && !u.TooSmall():
				r.Ready++
			case u.Status == StatusReady || u.WornOut():
				r.Dead++
			case u.Status == StatusDull:
				r.Dull++
			case u.Status == StatusGrinding:
				r.Grinding++
			}
		}
		for _, is := range s.Issues {
			if is.Item == it.ID {
				r.Out += is.Open
				if is.PartUsed {
					r.OutPart += is.Open
				}
			}
		}
		r.judge()
		rows = append(rows, r)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if stockRank[a.Status] != stockRank[b.Status] {
			return stockRank[a.Status] < stockRank[b.Status]
		}
		return strings.ToLower(a.Def.Code) < strings.ToLower(b.Def.Code)
	})
	return rows
}

func (r *StockRow) judge() {
	switch {
	case r.Def.Dropped:
		r.Status, r.Why = "dropped", "No longer stocked."
		return
	case r.Def.Min == nil:
		r.Status, r.Why = "no-minimum", "No minimum is set, so this type can never raise an alert."
		return
	case r.Ready > *r.Def.Min:
		r.Status, r.Why = "ok", fmt.Sprintf("%d ready, above the minimum of %d.", r.Ready, *r.Def.Min)
		return
	}
	coming := r.OnOrder + r.Grinding
	r.Why = fmt.Sprintf("%d ready, minimum %d.", r.Ready, *r.Def.Min)
	if coming > 0 {
		r.Why += fmt.Sprintf(" %d more on the way (on order or at the grinder).", coming)
	}
	if r.Ready+coming > *r.Def.Min {
		r.Status = "chase"
		r.Why += " Chase those before buying more."
	} else {
		r.Status = "reorder"
		r.Suggest = *r.Def.OrderTo - r.Ready - coming
	}
	if r.Dull > 0 {
		r.Why += fmt.Sprintf(" %s here can still be reground; send them first and buy that many fewer.", plural(r.Dull, "dull tool", "dull tools"))
	}
}

// HeldRow is one issue still out.
type HeldRow struct {
	Issue    int    `json:"issue"`
	Operator int    `json:"operator"`
	Name     string `json:"name"`
	Item     int    `json:"item"`
	Code     string `json:"code"`
	Unit     string `json:"unit"`
	Qty      int    `json:"qty"`
	Edges    int    `json:"edges"`
	PartUsed bool   `json:"partUsed"`
	On       string `json:"on"`
	Days     int    `json:"days"`
	Job      string `json:"job"`
}

// Held lists who has what, by name, longest out first.
func (s *State) Held(today string) []HeldRow {
	rows := []HeldRow{}
	for _, is := range s.Issues {
		if is.Open == 0 {
			continue
		}
		it, _ := s.item(is.Item)
		rows = append(rows, HeldRow{
			Issue: is.Seq, Operator: is.Operator, Name: s.person(is.Operator), Item: is.Item, Code: it.Def.Code, Unit: is.Unit,
			Qty: is.Open, Edges: it.Def.Edges, PartUsed: is.PartUsed, On: is.On, Days: daysSince(is.On, today), Job: is.Job,
		})
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.Operator != b.Operator {
			return strings.ToLower(a.Name) < strings.ToLower(b.Name)
		}
		if a.On != b.On {
			return a.On < b.On
		}
		return a.Issue < b.Issue
	})
	return rows
}

// UnitRow is one numbered tool with its regrind card.
type UnitRow struct {
	No       string  `json:"no"`
	Item     int     `json:"item"`
	Code     string  `json:"code"`
	Status   string  `json:"status"`
	Since    string  `json:"since"`
	Days     int     `json:"days"`
	Who      string  `json:"who"` // operator holding it or who lost it, or the grinder
	Regrinds int     `json:"regrinds"`
	Max      int     `json:"max"`
	Prior    int     `json:"prior"`
	Measure  string  `json:"measure"`
	Size     *Size   `json:"size"`
	MinSize  *Size   `json:"minSize"`
	Dead     bool    `json:"dead"`
	Spent    Money   `json:"spent"`
	Edges    int     `json:"edges"`
	Warning  string  `json:"warning"`
	Cycles   []Cycle `json:"cycles"`
}

// Tools lists every numbered tool.
func (s *State) Tools(today string) []UnitRow {
	rows := []UnitRow{}
	for _, u := range s.Units {
		r := UnitRow{
			No: u.No, Item: u.Item.ID, Code: u.Item.Def.Code, Status: u.Status, Since: u.Since, Days: daysSince(u.Since, today),
			Regrinds: u.Regrinds(), Max: u.Item.Def.MaxRegrinds, Prior: u.Prior, Measure: u.Item.Def.Measure, Size: u.Size, MinSize: u.Item.Def.MinSize,
			Dead: u.WornOut() || u.Status == StatusReady && u.TooSmall(), Spent: u.spent(), Edges: u.Edges, Warning: u.warning(), Cycles: u.Cycles,
		}
		switch is := s.Issues[u.With]; {
		case u.Status == StatusGrinding:
			r.Who = u.Vendor
		case is != nil && (u.Status == StatusOut || u.Status == StatusLost):
			r.Who = s.person(is.Operator)
		}
		rows = append(rows, r)
	}
	return rows
}

// fewTools is this program's own line below which an average says little.
const fewTools = 5

// CostRow is what the cutting edges of one tool type really cost.
//
// An edge counts once it was worn out or broken in use. A tool lost, or thrown
// away sharp, keeps its full cost and adds no edge. That is what makes the
// figure higher than the price list suggests, and it is meant to.
type CostRow struct {
	Item     int    `json:"item"`
	Code     string `json:"code"`
	Name     string `json:"name"`
	Numbered bool   `json:"numbered"`

	Pieces   int    `json:"pieces"` // finished tools, or counted pieces started, finished or lost
	Cost     Money  `json:"cost"`   // what those pieces and their regrinds cost
	Edges    int    `json:"edges"`  // edges they gave
	Possible int    `json:"possible"`
	PerEdge  *Money `json:"perEdge"`
	OnPaper  *Money `json:"onPaper"` // if every edge of every piece were used

	RegrindEach *Money `json:"regrindEach"`
	Lost        int    `json:"lost"`
	LostCost    Money  `json:"lostCost"`

	Few   bool     `json:"few"`
	Notes []string `json:"notes"`
}

// Costs works out cost per cutting edge for every tool type.
func (s *State) Costs() []CostRow {
	rows := []CostRow{}
	for _, stock := range s.Stock() {
		it, _ := s.item(stock.Item)
		r := CostRow{Item: it.ID, Code: it.Def.Code, Name: it.Def.Name, Numbered: it.Def.Numbered, Notes: []string{}}
		note := func(format string, args ...any) { r.Notes = append(r.Notes, fmt.Sprintf(format, args...)) }
		if it.Def.Numbered {
			s.costNumbered(it, &r, note)
		} else {
			r.Pieces, r.Cost, r.Edges, r.Lost, r.LostCost = it.Used, it.UsedCost, it.EdgesUsed, it.LostCount, it.LostCost
			r.Possible = it.Used * it.Def.Edges
			if it.Received {
				r.OnPaper = per(it.LastPrice, it.Def.Edges)
			}
			if n := it.Part + stock.OutPart; n > 0 {
				note("%s part-used, with edges still to come; their full cost is already in", pieces(n))
			}
			if it.lostPart > 0 {
				note("%s lost part-used: the price is in the money spent, but not in the money lost", pieces(it.lostPart))
			}
			if n := stock.Out - stock.OutPart; n > 0 {
				note("%s out with operators, not counted yet", pieces(n))
			}
		}
		r.PerEdge = per(r.Cost, r.Edges)
		if r.Pieces > 0 && r.Edges == 0 {
			note("money spent and no edge used")
		}
		r.Few = r.Pieces > 0 && r.Pieces < fewTools
		rows = append(rows, r)
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].Cost > rows[j].Cost })
	return rows
}

func (s *State) costNumbered(it *Item, r *CostRow, note func(string, ...any)) {
	var regrinds, free, inUse, before, inUseEdges int
	var regrindCost, inUseCost Money
	for _, u := range s.Units {
		if u.Item != it {
			continue
		}
		for _, c := range u.Cycles {
			if c.Result == Reground {
				regrinds++
				regrindCost += c.Cost
				if c.Cost == 0 {
					free++
				}
			}
		}
		if u.Status == StatusLost {
			r.Lost++
			r.LostCost += u.spent()
		}
		switch {
		case u.Prior > 0:
			before++
		case u.finished():
			r.Pieces++
			r.Cost += u.spent()
			r.Edges += u.Edges
		case u.Edges > 0 || u.Status == StatusOut:
			inUse++
			inUseCost += u.spent()
			inUseEdges += u.Edges
		}
	}
	lives := 1 + it.Def.MaxRegrinds
	r.Possible = r.Pieces * lives
	r.RegrindEach = per(regrindCost, regrinds)
	switch {
	case !it.Received:
	case it.Def.MaxRegrinds == 0:
		r.OnPaper = &it.LastPrice
	case regrinds > 0:
		r.OnPaper = per(it.LastPrice*Money(regrinds)+regrindCost*Money(it.Def.MaxRegrinds), regrinds*lives)
		if regrindCost >= it.LastPrice*Money(regrinds) {
			note("a regrind costs as much as a new tool or more")
		}
	}
	if inUse > 0 {
		note("%s still in use, not in the figure: %s spent and %s used so far", plural(inUse, "tool", "tools"), inUseCost, plural(inUseEdges, "edge", "edges"))
	}
	if before > 0 {
		note("%s came in already reground and left out: what was spent before is not known", plural(before, "tool", "tools"))
	}
	if free > 0 {
		note("%s entered at no cost", plural(free, "regrind", "regrinds"))
	}
}
