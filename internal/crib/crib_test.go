package crib

import (
	"bytes"
	"encoding/json"
	"math/rand"
	"reflect"
	"strings"
	"testing"
	"time"
)

var clock = time.Date(2026, 3, 31, 18, 0, 0, 0, time.UTC)

// book is a log under test. must and refuse take entries dated 1 March 2026
// unless they say otherwise.
type book struct {
	t   *testing.T
	log []Entry
	st  *State
}

func (b *book) must(e Entry) int {
	b.t.Helper()
	if e.On == "" {
		e.On = "2026-03-01"
	}
	log, st, err := Record(b.log, e, clock)
	if err != nil {
		b.t.Fatalf("%s refused: %v", e.Kind, err)
	}
	b.log, b.st = log, st
	return len(log)
}

func (b *book) refuse(want string, e Entry) {
	b.t.Helper()
	if e.On == "" {
		e.On = "2026-03-01"
	}
	if _, _, err := Record(b.log, e, clock); err == nil || !strings.Contains(err.Error(), want) {
		b.t.Fatalf("%s: want a refusal about %q, got %v", e.Kind, want, err)
	}
}

func ip(n int) *int { return &n }
func rs(s string) *Money {
	m, err := ParseMoney(s)
	if err != nil {
		panic(err)
	}
	return &m
}
func mm(s string) *Size {
	z, err := ParseSize(s)
	if err != nil {
		panic(err)
	}
	return &z
}

// newBook has one operator (#2), a four-edge insert (#3) and an end mill (#4)
// that takes 2 regrinds down to 9.5 mm.
func newBook(t *testing.T) (b *book, ravi, insert, mill int) {
	b = &book{t: t}
	b.must(Entry{Kind: KindCurrency, Currency: "INR"})
	ravi = b.must(Entry{Kind: KindOperator, Person: &Person{Name: "Ravi K"}})
	insert = b.must(Entry{Kind: KindItem, Def: &ItemDef{Code: "INS-A", Edges: 4, Min: ip(5), OrderTo: ip(20)}})
	mill = b.must(Entry{Kind: KindItem, Def: &ItemDef{Code: "EM10", Numbered: true, Min: ip(1), OrderTo: ip(4), MaxRegrinds: 2, Measure: "diameter", NewSize: mm("10"), MinSize: mm("9.5")}})
	return
}

func (b *book) stock(item int) StockRow {
	for _, r := range b.st.Stock() {
		if r.Item == item {
			return r
		}
	}
	b.t.Fatalf("no stock row for %d", item)
	return StockRow{}
}

func (b *book) cost(item int) CostRow {
	for _, r := range b.st.Costs() {
		if r.Item == item {
			return r
		}
	}
	b.t.Fatalf("no cost row for %d", item)
	return CostRow{}
}

func TestDecimalsAreExactAndStrict(t *testing.T) {
	for in, want := range map[string]Money{"0": 0, "1250.5": 125050, "1,25,000.05": 12500005, "125,000": 12500000, "0.07": 7, "10000000": maxMoney} {
		if got, err := ParseMoney(in); err != nil || got != want {
			t.Errorf("%q: got %v, %v", in, got, err)
		}
	}
	for _, in := range []string{"", "-5", "1,25", "1.234", "1e3", "12,34", "₹50", "10000000.01", "99999999999999999999"} {
		if got, err := ParseMoney(in); err == nil {
			t.Errorf("%q was read as %v", in, got)
		}
	}
	if got := mm("9.805").String() + " " + mm("9.8").String(); got != "9.805 9.80" {
		t.Errorf("sizes print as %s", got)
	}
	if _, err := ParseSize("0"); err == nil {
		t.Error("a size of 0 was accepted")
	}
	// 100.00 over 3 is 33.333, 200.00 over 3 is 66.667, 0.05 over 2 is 2.5 paise.
	if a, b, c := per(10000, 3), per(20000, 3), per(5, 2); *a != 3333 || *b != 6667 || *c != 3 {
		t.Errorf("rounding: %v %v %v", a, b, c)
	}
	if per(100, 0) != nil {
		t.Error("a cost over no edges must be no figure, not a number")
	}
}

// Misleading way 1: a cost per edge that assumes every edge was used and
// forgets the pieces that were lost.
func TestInsertCostCountsWasteAndLosses(t *testing.T) {
	b, ravi, ins, _ := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 10, Price: rs("400")})
	is := b.must(Entry{Kind: KindIssue, Item: ins, Qty: 6, Operator: ravi})

	if c := b.cost(ins); c.PerEdge != nil || c.Pieces != 0 || !strings.Contains(c.Notes[0], "6 pieces out") {
		t.Fatalf("nothing is finished yet: %+v", c)
	}
	b.refuse("count the edges", Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 4}})
	b.refuse("cannot be right", Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 4, Edges: ip(17)}})

	// 4 finished with 10 of their 16 edges used, 1 lost, 1 back unused.
	b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Unused: 1, Spent: 4, Lost: 1, Edges: ip(10)}})
	c := b.cost(ins)
	// 5 x 400 = 2,000 over 10 edges = 200, against 100 on paper.
	if *c.PerEdge != 20000 || *c.OnPaper != 10000 || c.Cost != 200000 || c.Possible != 20 || c.Lost != 1 || c.LostCost != 40000 {
		t.Fatalf("cost: %+v per %v", c, c.PerEdge)
	}
	if r := b.stock(ins); r.Ready != 5 || r.Out != 0 {
		t.Fatalf("stock: %+v", r)
	}
}

func TestPartUsedInsertsAreChargedOnceAndNotReady(t *testing.T) {
	b, ravi, ins, _ := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 2, Price: rs("400")})
	is := b.must(Entry{Kind: KindIssue, Item: ins, Qty: 2, Operator: ravi})
	b.refuse("cannot be right", Entry{Kind: KindReturn, Issue: is, Back: &Back{Part: 2, Edges: ip(1)}})
	b.refuse("cannot be right", Entry{Kind: KindReturn, Issue: is, Back: &Back{Part: 2, Edges: ip(7)}})
	b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Part: 2, Edges: ip(4)}})
	if r := b.stock(ins); r.Ready != 0 || r.Part != 2 {
		t.Fatalf("part-used pieces must not count as ready: %+v", r)
	}
	b.refuse("0 unused", Entry{Kind: KindIssue, Item: ins, Qty: 1, Operator: ravi})
	is = b.must(Entry{Kind: KindIssue, Item: ins, Qty: 2, PartUsed: true, Operator: ravi})
	if c := b.cost(ins); c.Cost != 80000 || !strings.Contains(c.Notes[0], "2 pieces part-used") {
		t.Fatalf("part-used pieces that are out are still part-used: %+v", c)
	}
	b.refuse("of only 8", Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 2, Edges: ip(5)}})
	b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 2, Edges: ip(4)}})
	if c := b.cost(ins); c.Cost != 80000 || c.Edges != 8 || *c.PerEdge != 10000 {
		t.Fatalf("each piece is paid for once: %+v", c)
	}
}

func (b *book) wearOut(unit string, operator int, how string) {
	b.t.Helper()
	is := b.must(Entry{Kind: KindIssue, Unit: unit, Operator: operator})
	b.must(Entry{Kind: KindReturn, Issue: is, Result: how})
}

func (b *book) regrind(unit, cost, size string) {
	b.t.Helper()
	b.must(Entry{Kind: KindRegrindOut, Units: []string{unit}})
	b.must(Entry{Kind: KindRegrindIn, Unit: unit, Result: Reground, Cost: rs(cost), Size: mm(size)})
}

func TestNumberedToolCostCountsLostLives(t *testing.T) {
	b, ravi, _, mill := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 4, Price: rs("3000")})

	// 001 lives its full life: 3 edges for 3,000 + 2 x 300.
	b.wearOut("EM10-001", ravi, Dull)
	b.regrind("EM10-001", "300", "9.8")
	b.wearOut("EM10-001", ravi, Dull)
	b.regrind("EM10-001", "300", "9.6")
	b.wearOut("EM10-001", ravi, Dull)
	if c := b.cost(mill); c.Pieces != 0 || c.PerEdge != nil || !strings.Contains(strings.Join(c.Notes, " "), "3600.00 spent and 3 edges used so far") {
		t.Fatalf("a tool not yet scrapped is not in the figure: %+v", c)
	}
	b.must(Entry{Kind: KindWriteOff, Unit: "EM10-001", Result: Scrapped, Note: "worn out"})
	if c := b.cost(mill); *c.PerEdge != 120000 || *c.OnPaper != 120000 || !c.Few {
		t.Fatalf("3,600 over 3 edges: %+v", c)
	}
	// 002 breaks on its first edge, 003 is lost sharp.
	b.wearOut("EM10-002", ravi, Broken)
	b.wearOut("EM10-003", ravi, Lost)
	c := b.cost(mill)
	// 3,600 + 3,000 + 3,000 = 9,600 over 4 edges = 2,400.
	if *c.PerEdge != 240000 || c.Edges != 4 || c.Possible != 9 || c.Lost != 1 || c.LostCost != 300000 {
		t.Fatalf("cost: %+v per %v", c, c.PerEdge)
	}
	// A lost tool that turns up dull did give its edge, and is in use again.
	b.must(Entry{Kind: KindFound, Unit: "EM10-003", Result: Dull})
	if c := b.cost(mill); c.Pieces != 2 || c.Lost != 0 || c.Edges != 4 || *c.PerEdge != 165000 {
		t.Fatalf("after finding it: %+v", c)
	}
}

func TestALostDullToolDoesNotGiveItsEdgeTwice(t *testing.T) {
	b, ravi, _, mill := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 1, Price: rs("3000")})
	b.wearOut("EM10-001", ravi, Dull)
	b.must(Entry{Kind: KindWriteOff, Unit: "EM10-001", Result: Lost, Note: "not in the tray"})
	b.refuse("was dull", Entry{Kind: KindFound, Unit: "EM10-001", Result: Sharp})
	b.must(Entry{Kind: KindFound, Unit: "EM10-001", Result: Dull})
	if n := b.st.Units[0].Edges; n != 1 {
		t.Fatalf("one sharp life, %d edges", n)
	}
}

func TestMoneySpentWithNoEdgeIsSaid(t *testing.T) {
	b, ravi, _, mill := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 1, Price: rs("3000")})
	b.wearOut("EM10-001", ravi, Lost)
	if c := b.cost(mill); c.PerEdge != nil || c.Cost != 300000 || !strings.Contains(strings.Join(c.Notes, " "), "no edge used") {
		t.Fatalf("%+v", c)
	}
}

func TestUsedToolsReceivedOnDayOneStayOutOfTheCost(t *testing.T) {
	b, ravi, _, mill := newBook(t)
	b.refuse("measure the diameter", Entry{Kind: KindReceive, Item: mill, Qty: 1, Price: rs("3000"), Prior: 1})
	b.refuse("0 to the limit", Entry{Kind: KindReceive, Item: mill, Qty: 1, Price: rs("3000"), Prior: 3, Size: mm("9.6")})
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 1, Price: rs("3000"), Prior: 1, Size: mm("9.8")})
	b.wearOut("EM10-001", ravi, Broken)
	if c := b.cost(mill); c.Pieces != 0 || c.PerEdge != nil || !strings.Contains(c.Notes[0], "left out") {
		t.Fatalf("%+v", c)
	}
}

// Misleading way 2: a full-looking shelf made of tools nobody can use.
func TestOnlyUsableToolsCountAsReady(t *testing.T) {
	b, ravi, _, mill := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 4, Price: rs("3000")})
	if r := b.stock(mill); r.Status != "ok" || r.Ready != 4 {
		t.Fatalf("%+v", r)
	}
	b.wearOut("EM10-001", ravi, Dull)
	b.wearOut("EM10-002", ravi, Dull)
	b.must(Entry{Kind: KindIssue, Unit: "EM10-003", Operator: ravi})
	r := b.stock(mill)
	// 1 ready, at the minimum of 1: buy back up to 4.
	if r.Status != "reorder" || r.Ready != 1 || r.Out != 1 || r.Dull != 2 || r.Suggest != 3 || !strings.Contains(r.Why, "2 dull tools here can still be reground") {
		t.Fatalf("%+v", r)
	}
	b.must(Entry{Kind: KindRegrindOut, Units: []string{"EM10-001"}, Vendor: "Sharp & Co"})
	if r = b.stock(mill); r.Status != "chase" || r.Ready != 1 || r.Suggest != 0 || !strings.Contains(r.Why, "Chase") {
		t.Fatalf("a tool at the grinder is on its way, not on the shelf: %+v", r)
	}
	// It comes back too small: on the shelf, but not ready.
	b.must(Entry{Kind: KindRegrindIn, Unit: "EM10-001", Result: Reground, Cost: rs("300"), Size: mm("9.4")})
	if r = b.stock(mill); r.Ready != 1 || r.Dead != 1 || r.Status != "reorder" {
		t.Fatalf("%+v", r)
	}
	b.refuse("below the limit", Entry{Kind: KindIssue, Unit: "EM10-001", Operator: ravi})
}

func TestReorderBoundaryAndOrders(t *testing.T) {
	b, ravi, ins, _ := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 6, Price: rs("400")})
	if r := b.stock(ins); r.Status != "ok" {
		t.Fatalf("6 against a minimum of 5: %+v", r)
	}
	b.must(Entry{Kind: KindIssue, Item: ins, Qty: 1, Operator: ravi})
	if r := b.stock(ins); r.Status != "reorder" || r.Suggest != 15 {
		t.Fatalf("5 is at the minimum: %+v", r)
	}
	b.must(Entry{Kind: KindOrder, Item: ins, Qty: 15})
	if r := b.stock(ins); r.Status != "chase" || r.Suggest != 0 || r.Ready != 5 {
		t.Fatalf("already ordered: %+v", r)
	}
	// 10 of the 15 arrive; the supplier will not send the rest.
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 10, Price: rs("410"), FromOrder: true})
	if r := b.stock(ins); r.OnOrder != 5 || r.Ready != 15 {
		t.Fatalf("%+v", r)
	}
	b.refuse("only 5", Entry{Kind: KindCloseOrder, Item: ins, Qty: 6})
	b.must(Entry{Kind: KindCloseOrder, Item: ins, Qty: 5})
	b.refuse("nothing is on order", Entry{Kind: KindReceive, Item: ins, Qty: 1, Price: rs("410"), FromOrder: true})
}

func TestNoMinimumIsNeverOK(t *testing.T) {
	b, _, _, _ := newBook(t)
	id := b.must(Entry{Kind: KindItem, Def: &ItemDef{Code: "TAP-M6", Edges: 1}})
	if r := b.stock(id); r.Status != "no-minimum" {
		t.Fatalf("%+v", r)
	}
	b.refuse("both", Entry{Kind: KindItem, Def: &ItemDef{Code: "X", Edges: 1, Min: ip(3)}})
	b.refuse("more than the minimum", Entry{Kind: KindItem, Def: &ItemDef{Code: "X", Edges: 1, Min: ip(3), OrderTo: ip(3)}})
}

// Misleading way 3: a reground tool passed off as new, or ground once too often.
func TestRegrindLimitsAndSizes(t *testing.T) {
	b, ravi, _, mill := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 2, Price: rs("3000")})
	b.refuse("not dull", Entry{Kind: KindRegrindOut, Units: []string{"EM10-001"}})
	b.wearOut("EM10-001", ravi, Dull)
	b.refuse("is dull, not ready", Entry{Kind: KindIssue, Unit: "EM10-001", Operator: ravi})
	b.must(Entry{Kind: KindRegrindOut, Units: []string{"EM10-001"}})
	back := Entry{Kind: KindRegrindIn, Unit: "EM10-001", Result: Reground, Cost: rs("300")}
	b.refuse("measure the diameter", back)
	back.Size = mm("10.1")
	b.refuse("it cannot be 10.10 mm", back)
	back.Size, back.Cost = mm("9.8"), nil
	b.refuse("give the cost", back)
	back.Cost = rs("300")
	n := b.must(back)
	if say := b.st.Say(b.log[n-1]); !strings.Contains(say, "9.80 mm now, not 10.00 mm") {
		t.Fatalf("the size must be said: %s", say)
	}
	n = b.must(Entry{Kind: KindIssue, Unit: "EM10-001", Operator: ravi})
	if say := b.st.Say(b.log[n-1]); !strings.Contains(say, "9.80 mm now, not 10.00 mm") {
		t.Fatalf("the operator must be told: %s", say)
	}
	b.must(Entry{Kind: KindReturn, Issue: n, Result: Dull})
	b.regrind("EM10-001", "300", "9.7")
	b.wearOut("EM10-001", ravi, Dull)
	b.refuse("no regrind left (2 of 2", Entry{Kind: KindRegrindOut, Units: []string{"EM10-001"}})
	if u := b.st.Tools("2026-03-31")[0]; !u.Dead || u.Regrinds != 2 || len(u.Cycles) != 2 || u.Spent != 360000 {
		t.Fatalf("%+v", u)
	}

	// Already at the size limit: usable once more, but not to be ground again.
	b.wearOut("EM10-002", ravi, Dull)
	b.regrind("EM10-002", "300", "9.5")
	b.wearOut("EM10-002", ravi, Dull)
	b.refuse("limit 9.50 mm", Entry{Kind: KindRegrindOut, Units: []string{"EM10-002"}})
}

func TestRejectedRegrindIsScrapAndIsPaidFor(t *testing.T) {
	b, ravi, _, mill := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 1, Price: rs("3000")})
	b.wearOut("EM10-001", ravi, Dull)
	b.must(Entry{Kind: KindRegrindOut, Units: []string{"EM10-001"}})
	b.must(Entry{Kind: KindRegrindIn, Unit: "EM10-001", Result: Rejected, Cost: rs("50")})
	if c := b.cost(mill); c.Cost != 305000 || *c.PerEdge != 305000 || c.RegrindEach != nil {
		t.Fatalf("%+v", c)
	}
	if u := b.st.Tools("2026-03-31")[0]; u.Regrinds != 0 || u.Status != StatusScrapped {
		t.Fatalf("%+v", u)
	}
}

// Misleading way 4: "nothing out" or "back in the crib" when it is not so.
func TestCustody(t *testing.T) {
	b, ravi, ins, mill := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 10, Price: rs("400")})
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 1, Price: rs("3000")})
	first := b.must(Entry{Kind: KindIssue, Item: ins, Qty: 6, Operator: ravi, On: "2026-03-10", Job: "J-14"})
	b.must(Entry{Kind: KindIssue, Unit: "EM10-001", Operator: ravi, On: "2026-03-05"})
	b.refuse("the crib has 4", Entry{Kind: KindIssue, Item: ins, Qty: 5, Operator: ravi})
	b.refuse("is out, not ready", Entry{Kind: KindIssue, Unit: "EM10-001", Operator: ravi})
	b.refuse("already on the list", Entry{Kind: KindOperator, Person: &Person{Name: "ravi k"}})
	b.refuse("choose a person", Entry{Kind: KindIssue, Item: ins, Qty: 1, Operator: 99})
	b.refuse("is out", Entry{Kind: KindWriteOff, Unit: "EM10-001", Result: Lost, Note: "x"})

	held := b.st.Held("2026-03-31")
	if len(held) != 2 || held[0].Unit != "EM10-001" || held[0].Days != 26 || held[1].Qty != 6 || held[1].Job != "J-14" {
		t.Fatalf("longest out first: %+v", held)
	}
	b.refuse("cannot be dated", Entry{Kind: KindReturn, Issue: first, Back: &Back{Unused: 1}, On: "2026-03-09"})
	b.refuse("adds up to 7", Entry{Kind: KindReturn, Issue: first, Back: &Back{Unused: 7}, On: "2026-03-11"})
	b.must(Entry{Kind: KindReturn, Issue: first, Back: &Back{Unused: 2}, On: "2026-03-11"})
	if held = b.st.Held("2026-03-31"); held[1].Qty != 4 {
		t.Fatalf("a part return leaves the rest out: %+v", held)
	}
	b.refuse("still has 5 pieces out", Entry{Kind: KindOperator, Operator: ravi, Person: &Person{Name: "Ravi K", Left: true}})
	b.refuse("future", Entry{Kind: KindReturn, Issue: first, Back: &Back{Unused: 1}, On: "2026-04-01"})
	b.refuse("cannot be dated", Entry{Kind: KindReturn, Issue: first + 1, Result: Dull, On: "2026-03-04"})
}

// Misleading way 5: history that changes behind the reader's back, or a late
// correction that gives other figures than the right entry would have.
func TestLateCorrectionEqualsRightFirstTime(t *testing.T) {
	play := func(wrongFirst bool) *book {
		b, ravi, ins, mill := newBook(t)
		price, edges := "400", 10
		if wrongFirst {
			price, edges = "4000", 16
		}
		buy := b.must(Entry{Kind: KindReceive, Item: ins, Qty: 5, Price: rs(price)})
		b.must(Entry{Kind: KindReceive, Item: mill, Qty: 2, Price: rs("3000")})
		is := b.must(Entry{Kind: KindIssue, Item: ins, Qty: 5, Operator: ravi})
		ret := b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 4, Lost: 1, Edges: ip(edges)}})
		b.must(Entry{Kind: KindReceive, Item: ins, Qty: 5, Price: rs("500")})
		b.must(Entry{Kind: KindCount, Item: ins, Counted: ip(4), CountedPart: ip(0)})
		if wrongFirst {
			before := append([]Entry(nil), b.log...)
			b.refuse("say why", Entry{Kind: KindReturn, Corrects: ret, Issue: is, Back: &Back{Spent: 4, Lost: 1, Edges: ip(10)}})
			b.must(Entry{Kind: KindReturn, Corrects: ret, Reason: "miscounted", Issue: is, Back: &Back{Spent: 4, Lost: 1, Edges: ip(12)}})
			b.must(Entry{Kind: KindReturn, Corrects: ret, Reason: "again", Issue: is, Back: &Back{Spent: 4, Lost: 1, Edges: ip(10)}})
			b.must(Entry{Kind: KindReceive, Corrects: buy, Reason: "box price", Item: ins, Qty: 5, Price: rs("400")})
			if !reflect.DeepEqual(before, b.log[:len(before)]) {
				t.Fatal("a correction changed an old line")
			}
		}
		return b
	}
	right, late := play(false), play(true)
	for name, get := range map[string]func(*State) any{
		"stock": func(s *State) any { return s.Stock() }, "costs": func(s *State) any { return s.Costs() },
		"held": func(s *State) any { return s.Held("2026-03-31") }, "tools": func(s *State) any { return s.Tools("2026-03-31") },
	} {
		a, _ := json.Marshal(get(right.st))
		c, _ := json.Marshal(get(late.st))
		if !bytes.Equal(a, c) {
			t.Errorf("%s differ:\n%s\n%s", name, a, c)
		}
	}
}

func TestCorrectionsThatBreakLaterEntriesAreRefusedByName(t *testing.T) {
	b, ravi, ins, mill := newBook(t)
	buy := b.must(Entry{Kind: KindReceive, Item: ins, Qty: 10, Price: rs("400")})
	is := b.must(Entry{Kind: KindIssue, Item: ins, Qty: 8, Operator: ravi})
	b.refuse("impossible", Entry{Kind: KindReceive, Corrects: buy, Reason: "short", Item: ins, Qty: 7, Price: rs("400")})
	b.refuse("entry #6", Entry{Corrects: buy, Void: true, Reason: "wrong"})
	b.refuse("cannot be a", Entry{Kind: KindOrder, Corrects: buy, Reason: "x", Item: ins, Qty: 7})
	void := b.must(Entry{Corrects: is, Void: true, Reason: "typed twice"})
	if len(b.st.Held("2026-03-31")) != 0 || b.stock(ins).Ready != 10 {
		t.Fatal("the cancelled issue still counts")
	}
	b.refuse("not an original", Entry{Corrects: void, Void: true, Reason: "x"})
	b.refuse("prices are already recorded", Entry{Kind: KindCurrency, Currency: "PHP"})

	rows := b.st.History(b.log)
	if len(rows) != len(b.log) || rows[0].Text != "Cancels #6" || rows[1].CorrectedBy != void {
		t.Fatalf("both lines stay visible: %+v", rows[:2])
	}

	// Numbers are etched on shanks: cancelled ones are not given out again.
	first := b.must(Entry{Kind: KindReceive, Item: mill, Qty: 3, Price: rs("3000")})
	b.must(Entry{Kind: KindReceive, Corrects: first, Reason: "only 2 came", Item: mill, Qty: 2, Price: rs("3000")})
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 1, Price: rs("3000")})
	var numbers []string
	for _, u := range b.st.Units {
		numbers = append(numbers, u.No)
	}
	if got := strings.Join(numbers, " "); got != "EM10-001 EM10-002 EM10-004" {
		t.Fatalf("numbers: %s", got)
	}
	b.must(Entry{Kind: KindReceive, Corrects: first, Reason: "3 after all", Item: mill, Qty: 3, Price: rs("3000")})
	if b.st.unitByNo["EM10-003"] == nil {
		t.Fatal("the number already etched should come back")
	}
}

func TestATypeCannotChangeItsNaturePartWay(t *testing.T) {
	b, _, ins, mill := newBook(t)
	b.refuse("cannot change part-way", Entry{Kind: KindItem, Item: ins, Def: &ItemDef{Code: "INS-A", Edges: 8}})
	b.refuse("already a tool type", Entry{Kind: KindItem, Def: &ItemDef{Code: "ins-a", Edges: 8}})
	b.refuse("only a numbered tool", Entry{Kind: KindItem, Def: &ItemDef{Code: "Z", Edges: 8, MaxRegrinds: 1}})
	b.refuse("smaller limit", Entry{Kind: KindItem, Def: &ItemDef{Code: "Z", Numbered: true, Measure: "diameter", NewSize: mm("8")}})
	b.must(Entry{Kind: KindItem, Item: mill, Def: &ItemDef{Code: "EM10", Numbered: true, Edges: 1, MaxRegrinds: 3, Measure: "diameter", NewSize: mm("10"), MinSize: mm("9.4")}})
}

// Misleading way 6: prices. A later price must not rewrite what older pieces
// cost, and pieces that turn up again must undo their loss.
func TestCostUsesWhatEachPieceCost(t *testing.T) {
	b, ravi, ins, _ := newBook(t)
	b.refuse("price of one piece", Entry{Kind: KindReceive, Item: ins, Qty: 3})
	b.refuse("price of one piece", Entry{Kind: KindReceive, Item: ins, Qty: 3, Price: rs("0")})
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 3, Price: rs("400")})
	is := b.must(Entry{Kind: KindIssue, Item: ins, Qty: 2, Operator: ravi})
	b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 2, Edges: ip(8)}})
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 10, Price: rs("900")})
	if c := b.cost(ins); c.Cost != 80000 || *c.OnPaper != 22500 {
		t.Fatalf("a new price changed an old cost: %+v", c)
	}
	// 11 on the books, 8 on the shelf: 3 lost, at 400 + 900 + 900.
	b.refuse("part-used", Entry{Kind: KindCount, Item: ins, Counted: ip(8)})
	b.must(Entry{Kind: KindCount, Item: ins, Counted: ip(8), CountedPart: ip(0)})
	if c := b.cost(ins); c.Lost != 3 || c.LostCost != 220000 || *c.PerEdge != 37500 {
		t.Fatalf("%+v per %v", c, c.PerEdge)
	}
	// Two turn up again.
	b.must(Entry{Kind: KindCount, Item: ins, Counted: ip(10), CountedPart: ip(0)})
	if c := b.cost(ins); c.Lost != 1 || c.LostCost != 40000 || c.Cost != 120000 {
		t.Fatalf("finding pieces must undo their loss: %+v", c)
	}
	b.refuse("book the return first", Entry{Kind: KindCount, Item: ins, Counted: ip(10), CountedPart: ip(1)})
}

// Whatever happens, pieces and money must add up: everything received is on the
// shelf, with someone, or used, and its price is in exactly one of those places.
func TestNothingAppearsOrVanishes(t *testing.T) {
	rng := rand.New(rand.NewSource(65))
	for round := 0; round < 60; round++ {
		b, ravi, ins, _ := newBook(t)
		pieces, paid, accepted := 0, Money(0), 0
		var issues []int
		for step := 0; step < 60; step++ {
			n := 1 + rng.Intn(6)
			var e Entry
			switch rng.Intn(6) {
			case 0:
				p := Money(100 * (1 + rng.Intn(900)))
				e = Entry{Kind: KindReceive, Item: ins, Qty: n, Price: &p}
			case 1, 2:
				e = Entry{Kind: KindIssue, Item: ins, Qty: n, Operator: ravi, PartUsed: rng.Intn(3) == 0}
			case 3, 4:
				if len(issues) == 0 {
					continue
				}
				e = Entry{Kind: KindReturn, Issue: issues[rng.Intn(len(issues))], Back: &Back{Unused: rng.Intn(2), Part: rng.Intn(2), Spent: rng.Intn(3), Lost: rng.Intn(2), Edges: ip(rng.Intn(8))}}
			case 5:
				ready := b.stock(ins).Ready
				e = Entry{Kind: KindCount, Item: ins, Counted: ip(max(0, ready-rng.Intn(2))), CountedPart: ip(b.stock(ins).Part)}
			}
			e.On = "2026-03-01"
			log, st, err := Record(b.log, e, clock)
			if err != nil {
				continue
			}
			accepted++
			b.log, b.st = log, st
			if e.Kind == KindReceive {
				pieces, paid = pieces+n, paid+Money(n)**e.Price
			}
			if e.Kind == KindIssue {
				issues = append(issues, len(log))
			}
			it, r := st.Items[0], b.stock(ins)
			unopened, value := 0, Money(0)
			for _, l := range it.lots {
				unopened, value = unopened+l.qty, value+Money(l.qty)*l.price
			}
			if unopened != r.Ready+r.Out-r.OutPart || unopened+it.Used != pieces || value+it.UsedCost != paid {
				t.Fatalf("round %d after %+v: unopened %d, used %d, received %d; value %v + %v, paid %v", round, e, unopened, it.Used, pieces, value, it.UsedCost, paid)
			}
			if r.Ready < 0 || r.Part < 0 || it.EdgesUsed > it.Used*4 {
				t.Fatalf("round %d: %+v", round, r)
			}
		}
		if accepted < 10 {
			t.Fatalf("round %d hardly tested anything: %d entries", round, accepted)
		}
	}
}

func TestCSVNeutralisesFormulas(t *testing.T) {
	b, _, _, _ := newBook(t)
	b.must(Entry{Kind: KindOperator, Person: &Person{Name: "=cmd()"}})
	var out bytes.Buffer
	if err := b.st.WriteHistoryCSV(&out, b.log); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, ",'=cmd(): on the list,") || strings.Count(got, "\n") != len(b.log)+1 {
		t.Fatalf("%s", got)
	}
}

func TestAPartUsedPieceCannotGiveAllItsEdgesAgain(t *testing.T) {
	b, ravi, ins, _ := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 5, Price: rs("400")})
	is := b.must(Entry{Kind: KindIssue, Item: ins, Qty: 5, Operator: ravi})
	// Edges wasted on the 4 finished ones leave the overall total far from its limit.
	b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 4, Part: 1, Edges: ip(5)}})
	is = b.must(Entry{Kind: KindIssue, Item: ins, Qty: 1, PartUsed: true, Operator: ravi})
	b.refuse("between 0 and 3", Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 1, Edges: ip(4)}})
	b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 1, Edges: ip(3)}})
}

func TestAToolCannotMoveBeforeItsLastMove(t *testing.T) {
	b, ravi, _, mill := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 1, Price: rs("3000")})
	is := b.must(Entry{Kind: KindIssue, Unit: "EM10-001", Operator: ravi, On: "2026-03-10"})
	b.must(Entry{Kind: KindReturn, Issue: is, Result: Dull, On: "2026-03-12"})
	b.refuse("already dull on 2026-03-12", Entry{Kind: KindRegrindOut, Units: []string{"EM10-001"}, On: "2026-03-11"})
}

func TestPiecesNeverBookedAreNotFree(t *testing.T) {
	b, ravi, ins, _ := newBook(t)
	b.refuse("with a price first", Entry{Kind: KindCount, Item: ins, Counted: ip(2), CountedPart: ip(0)})
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 1, Price: rs("400")})
	b.must(Entry{Kind: KindCount, Item: ins, Counted: ip(3), CountedPart: ip(0)})
	is := b.must(Entry{Kind: KindIssue, Item: ins, Qty: 3, Operator: ravi})
	b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Spent: 3, Edges: ip(12)}})
	if c := b.cost(ins); c.Cost != 120000 || *c.PerEdge != 10000 {
		t.Fatalf("%+v", c)
	}
}

// A name beside a lost tool can cost a worker money. It belongs there only when
// the tool was lost while that person had it.
func TestAToolLostInTheCribNamesNobody(t *testing.T) {
	b, ravi, _, mill := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: mill, Qty: 2, Price: rs("3000")})
	who := func(no string) string {
		for _, u := range b.st.Tools("2026-03-31") {
			if u.No == no {
				return u.Who
			}
		}
		return "no such tool"
	}
	b.wearOut("EM10-001", ravi, Dull)
	b.must(Entry{Kind: KindRegrindOut, Units: []string{"EM10-001"}})
	b.must(Entry{Kind: KindWriteOff, Unit: "EM10-001", Result: Lost, Note: "the grinder cannot find it"})
	if got := who("EM10-001"); got != "" {
		t.Fatalf("lost at the grinder, blamed on %q", got)
	}
	b.wearOut("EM10-002", ravi, Lost)
	if got := who("EM10-002"); got != "Ravi K" {
		t.Fatalf("lost by Ravi K, shown as %q", got)
	}
	b.must(Entry{Kind: KindFound, Unit: "EM10-002", Result: Sharp})
	b.must(Entry{Kind: KindWriteOff, Unit: "EM10-002", Result: Lost, Note: "gone from the drawer"})
	if got := who("EM10-002"); got != "" {
		t.Fatalf("found, then lost in the crib, blamed on %q", got)
	}
}

func TestLostPartUsedPiecesAreNotShownAsFree(t *testing.T) {
	b, ravi, ins, _ := newBook(t)
	b.must(Entry{Kind: KindReceive, Item: ins, Qty: 6, Price: rs("400")})
	is := b.must(Entry{Kind: KindIssue, Item: ins, Qty: 1, Operator: ravi})
	b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Part: 1, Edges: ip(1)}})
	is = b.must(Entry{Kind: KindIssue, Item: ins, Qty: 1, PartUsed: true, Operator: ravi})
	b.must(Entry{Kind: KindReturn, Issue: is, Back: &Back{Lost: 1}})
	c := b.cost(ins)
	if c.Lost != 1 || c.LostCost != 0 || !strings.Contains(strings.Join(c.Notes, " "), "1 piece lost part-used") {
		t.Fatalf("a lost part-used piece with no word about its price: %+v", c)
	}
}
