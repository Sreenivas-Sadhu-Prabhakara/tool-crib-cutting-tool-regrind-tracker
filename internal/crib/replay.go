package crib

import (
	"errors"
	"fmt"
	"strings"
)

// Where a numbered tool can be.
const (
	StatusReady    = "ready"    // sharp, in the crib
	StatusOut      = "out"      // with an operator
	StatusDull     = "dull"     // in the crib, needs a regrind
	StatusGrinding = "grinding" // away being reground
	StatusScrapped = "scrapped"
	StatusLost     = "lost"
)

// State is everything the log says is true now. It is never stored: it is
// replayed from the log on every start and after every entry.
type State struct {
	Currency  string
	Items     []*Item
	Operators []*Operator
	Units     []*Unit
	Issues    map[int]*Issue

	unitByNo map[string]*Unit
	priced   bool
}

type lot struct {
	qty   int
	price Money
}

// Item is one tool type. The counters below Def are for counted types only.
type Item struct {
	ID  int
	Def ItemDef

	OnOrder   int
	LastPrice Money
	Received  bool

	Ready int // unused, in the crib
	Part  int // part-used, in the crib

	lots     []lot // unused pieces and what was paid for them, oldest first
	lostLots []lot // unused pieces lost, so that finding them undoes the cost
	lostPart int

	Used      int   // pieces whose cost has been counted: started, finished or lost
	UsedCost  Money //
	EdgesUsed int
	LostCount int
	LostCost  Money
}

// Operator is a person tools are issued to.
type Operator struct {
	ID int
	Person
}

// Unit is one numbered tool.
type Unit struct {
	No     string
	Item   *Item
	Status string
	Since  string // when it got that status; nothing may be dated before it
	With   int    // the open issue, or the one it was lost on
	Vendor string

	Price  Money
	Size   *Size
	Prior  int
	Cycles []Cycle
	Edges  int // sharp lives used up
	sharp  bool
}

// Cycle is one trip to the grinder and back.
type Cycle struct {
	Out    string `json:"out"`
	In     string `json:"in"`
	Vendor string `json:"vendor"`
	Result string `json:"result"`
	Cost   Money  `json:"cost"`
	Size   *Size  `json:"size"`
}

// Regrinds counts the regrinds a tool has had, before this log and in it.
func (u *Unit) Regrinds() int {
	n := u.Prior
	for _, c := range u.Cycles {
		if c.Result == Reground {
			n++
		}
	}
	return n
}

// TooSmall reports a tool ground below the limit of its type.
func (u *Unit) TooSmall() bool {
	return u.Size != nil && u.Item.Def.MinSize != nil && *u.Size < *u.Item.Def.MinSize
}

// WornOut reports a dull tool with no regrind left in it.
func (u *Unit) WornOut() bool {
	d := u.Item.Def
	atLimit := u.Size != nil && d.MinSize != nil && *u.Size <= *d.MinSize
	return u.Status == StatusDull && (u.Regrinds() >= d.MaxRegrinds || atLimit)
}

func (u *Unit) finished() bool { return u.Status == StatusScrapped || u.Status == StatusLost }

func (u *Unit) spent() Money {
	total := u.Price
	for _, c := range u.Cycles {
		total += c.Cost
	}
	return total
}

func (u *Unit) wear() {
	if u.sharp {
		u.Edges, u.sharp = u.Edges+1, false
	}
}

// Issue is tools handed to one operator, and how many are still out.
type Issue struct {
	Seq      int
	On       string
	Item     int
	Unit     string
	Operator int
	Open     int
	PartUsed bool
	Job      string
}

// ReplayError says which entry of the log could not have happened.
type ReplayError struct {
	Seq int
	Err error
}

func (e *ReplayError) Error() string { return fmt.Sprintf("entry #%d: %v", e.Seq, e.Err) }

// Effective is the log as corrected: every correction takes the place of the
// entry it corrects, so putting a mistake right late gives the same figures as
// never having made it.
func Effective(log []Entry) ([]Entry, error) {
	out := make([]Entry, 0, len(log))
	at := map[int]int{}
	for i, e := range log {
		if e.Seq != i+1 {
			return nil, &ReplayError{e.Seq, fmt.Errorf("the log is out of order; line %d should be #%d", i+1, i+1)}
		}
		if e.Corrects == 0 {
			at[e.Seq] = len(out)
			out = append(out, e)
			continue
		}
		slot, ok := at[e.Corrects]
		if !ok {
			return nil, &ReplayError{e.Seq, fmt.Errorf("there is no original entry #%d to correct", e.Corrects)}
		}
		if e.Kind != out[slot].Kind {
			return nil, &ReplayError{e.Seq, fmt.Errorf("a correction of a %q entry cannot be a %q entry", out[slot].Kind, e.Kind)}
		}
		if strings.TrimSpace(e.Reason) == "" {
			return nil, &ReplayError{e.Seq, errors.New("say why the entry is being corrected")}
		}
		e.Seq = e.Corrects
		out[slot] = e
	}
	return out, nil
}

// Replay works out the state from the whole log.
func Replay(log []Entry) (*State, error) {
	entries, err := Effective(log)
	if err != nil {
		return nil, err
	}
	s := &State{Issues: map[int]*Issue{}, unitByNo: map[string]*Unit{}}
	for _, e := range entries {
		if e.Void {
			continue
		}
		if err := s.apply(e); err != nil {
			return nil, &ReplayError{e.Seq, err}
		}
	}
	return s, nil
}

func (s *State) item(id int) (*Item, error) {
	for _, it := range s.Items {
		if it.ID == id {
			return it, nil
		}
	}
	return nil, errors.New("choose a tool type from the list")
}

func (s *State) counted(id int) (*Item, error) {
	it, err := s.item(id)
	if err == nil && it.Def.Numbered {
		err = fmt.Errorf("%s is tracked by number; choose the tool itself", it.Def.Code)
	}
	return it, err
}

func (s *State) operator(id int) (*Operator, error) {
	for _, o := range s.Operators {
		if o.ID == id {
			return o, nil
		}
	}
	return nil, errors.New("choose a person from the list")
}

func (s *State) code(id int) string {
	if it, err := s.item(id); err == nil {
		return it.Def.Code
	}
	return "(cancelled tool type)"
}

func (s *State) person(id int) string {
	if o, err := s.operator(id); err == nil {
		return o.Name
	}
	return "(cancelled name)"
}

// move changes a numbered tool's status, refusing a date before its last move.
func (u *Unit) move(status, on string) error {
	if on < u.Since {
		return fmt.Errorf("%s was already %s on %s; this cannot be dated %s", u.No, u.Status, u.Since, on)
	}
	u.Status, u.Since = status, on
	if status != StatusLost {
		u.With = 0 // back in the crib's care: a later loss is not the last holder's
	}
	return nil
}

func (s *State) unit(no string, want ...string) (*Unit, error) {
	u := s.unitByNo[no]
	if u == nil {
		return nil, fmt.Errorf("there is no tool numbered %q", no)
	}
	for _, w := range want {
		if u.Status == w {
			return u, nil
		}
	}
	return nil, fmt.Errorf("%s is %s, not %s", no, u.Status, strings.Join(want, " or "))
}

func checkQty(n int) error {
	if n < 1 || n > maxQty {
		return fmt.Errorf("the quantity must be 1 to %d pieces", maxQty)
	}
	return nil
}

func (s *State) apply(e Entry) error {
	switch e.Kind {
	case KindCurrency:
		return s.applyCurrency(e)
	case KindItem:
		return s.applyItem(e)
	case KindOperator:
		return s.applyOperator(e)
	case KindReceive:
		return s.applyReceive(e)
	case KindOrder, KindCloseOrder:
		return s.applyOrder(e)
	case KindIssue:
		return s.applyIssue(e)
	case KindReturn:
		return s.applyReturn(e)
	case KindRegrindOut:
		return s.applyRegrindOut(e)
	case KindRegrindIn:
		return s.applyRegrindIn(e)
	case KindWriteOff:
		return s.applyWriteOff(e)
	case KindFound:
		return s.applyFound(e)
	case KindCount:
		return s.applyCount(e)
	}
	return fmt.Errorf("unknown kind of entry %q", e.Kind)
}

func (s *State) applyCurrency(e Entry) error {
	if e.Currency != "INR" && e.Currency != "PHP" {
		return errors.New("the currency must be INR or PHP")
	}
	if s.priced {
		return errors.New("prices are already recorded in " + s.Currency + "; correct the first currency entry in the history instead")
	}
	s.Currency = e.Currency
	return nil
}

func (s *State) applyItem(e Entry) error {
	if e.Def == nil {
		return errors.New("the tool type is missing")
	}
	d := *e.Def
	if err := d.check(); err != nil {
		return err
	}
	for _, it := range s.Items {
		if it.ID != e.Item && strings.EqualFold(it.Def.Code, d.Code) {
			return fmt.Errorf("there is already a tool type %s", it.Def.Code)
		}
	}
	if e.Item == 0 {
		s.Items = append(s.Items, &Item{ID: e.Seq, Def: d})
		return nil
	}
	it, err := s.item(e.Item)
	if err != nil {
		return err
	}
	if it.Def.Numbered != d.Numbered || it.Def.Edges != d.Edges || it.Def.Measure != d.Measure {
		return errors.New("how a type is tracked, its edges a piece and what a regrind takes off cannot change part-way; correct the entry that created it")
	}
	it.Def = d
	return nil
}

func (s *State) applyOperator(e Entry) error {
	if e.Person == nil || strings.TrimSpace(e.Person.Name) == "" || len(e.Person.Name) > 80 {
		return errors.New("give a name of 1 to 80 characters")
	}
	p := Person{Name: strings.TrimSpace(e.Person.Name), Left: e.Person.Left}
	for _, o := range s.Operators {
		if o.ID != e.Operator && strings.EqualFold(o.Name, p.Name) {
			return fmt.Errorf("%s is already on the list; add an initial or a badge number to tell them apart", o.Name)
		}
	}
	if e.Operator == 0 {
		s.Operators = append(s.Operators, &Operator{ID: e.Seq, Person: p})
		return nil
	}
	o, err := s.operator(e.Operator)
	if err != nil {
		return err
	}
	if p.Left {
		if n := s.holding(o.ID); n > 0 {
			return fmt.Errorf("%s still has %s out; book them back or lost first", o.Name, pieces(n))
		}
	}
	o.Person = p
	return nil
}

func (s *State) holding(operator int) int {
	n := 0
	for _, is := range s.Issues {
		if is.Operator == operator {
			n += is.Open
		}
	}
	return n
}

func (s *State) applyReceive(e Entry) error {
	if s.Currency == "" {
		return errors.New("choose the currency first")
	}
	it, err := s.item(e.Item)
	if err != nil {
		return err
	}
	if err := checkQty(e.Qty); err != nil {
		return err
	}
	if e.Price == nil || *e.Price <= 0 {
		return errors.New("give the price of one piece; without it the cost per edge would come out too low")
	}
	if e.FromOrder {
		if it.OnOrder == 0 {
			return fmt.Errorf("nothing is on order for %s", it.Def.Code)
		}
		it.OnOrder -= min(it.OnOrder, e.Qty)
	}
	s.priced, it.Received, it.LastPrice = true, true, *e.Price
	if !it.Def.Numbered {
		if e.Prior != 0 || e.Size != nil {
			return errors.New("only a numbered tool can have been reground")
		}
		it.Ready += e.Qty
		it.lots = append(it.lots, lot{e.Qty, *e.Price})
		return nil
	}

	size := it.Def.NewSize
	switch {
	case e.Prior < 0 || e.Prior > it.Def.MaxRegrinds:
		return fmt.Errorf("the regrinds already done must be 0 to the limit of %d", it.Def.MaxRegrinds)
	case e.Prior == 0 && e.Size != nil:
		return errors.New("give a size only for a tool that was reground before")
	case e.Size != nil && it.Def.Measure == "":
		return fmt.Errorf("no size is kept for %s", it.Def.Code)
	case e.Prior > 0 && it.Def.Measure != "":
		if e.Size == nil || *e.Size > *size {
			return fmt.Errorf("measure the %s now; it cannot be more than the new %s mm", it.Def.Measure, size)
		}
		size = e.Size
	}
	if len(e.Units) != e.Qty {
		return errors.New("every numbered tool needs its own number")
	}
	for _, no := range e.Units {
		if s.unitByNo[no] != nil {
			return fmt.Errorf("the number %s is already taken", no)
		}
		u := &Unit{No: no, Item: it, Status: StatusReady, Since: e.On, Price: *e.Price, Size: size, Prior: e.Prior, sharp: true}
		s.unitByNo[no] = u
		s.Units = append(s.Units, u)
	}
	return nil
}

func (s *State) applyOrder(e Entry) error {
	it, err := s.item(e.Item)
	if err != nil {
		return err
	}
	if err := checkQty(e.Qty); err != nil {
		return err
	}
	if e.Kind == KindOrder {
		it.OnOrder += e.Qty
		return nil
	}
	if e.Qty > it.OnOrder {
		return fmt.Errorf("only %d of %s are on order", it.OnOrder, it.Def.Code)
	}
	it.OnOrder -= e.Qty
	return nil
}

func (s *State) applyIssue(e Entry) error {
	o, err := s.operator(e.Operator)
	if err != nil {
		return err
	}
	if o.Left {
		return fmt.Errorf("%s has left; nothing can be issued", o.Name)
	}
	is := &Issue{Seq: e.Seq, On: e.On, Operator: o.ID, PartUsed: e.PartUsed, Job: e.Job}
	if e.Unit != "" {
		u, err := s.unit(e.Unit, StatusReady)
		if err != nil {
			return err
		}
		if u.TooSmall() {
			return fmt.Errorf("%s is %s mm, below the limit of %s mm; scrap it", u.No, u.Size, u.Item.Def.MinSize)
		}
		if err := u.move(StatusOut, e.On); err != nil {
			return err
		}
		u.With, is.Unit, is.Item, is.Open = e.Seq, u.No, u.Item.ID, 1
		s.Issues[e.Seq] = is
		return nil
	}
	it, err := s.counted(e.Item)
	if err != nil {
		return err
	}
	if err := checkQty(e.Qty); err != nil {
		return err
	}
	box, name := &it.Ready, "unused"
	if e.PartUsed {
		box, name = &it.Part, "part-used"
	}
	if e.Qty > *box {
		return fmt.Errorf("the crib has %d %s %s, not %d; count the shelf if that is wrong", *box, name, it.Def.Code, e.Qty)
	}
	*box -= e.Qty // their cost stays in lots until they are used or lost
	is.Item, is.Open = it.ID, e.Qty
	s.Issues[e.Seq] = is
	return nil
}

// charge moves the cost of n unused pieces, oldest first, into the used cost.
func (it *Item) charge(n int) []lot {
	var taken []lot
	it.Used += n
	for n > 0 && len(it.lots) > 0 {
		take := min(n, it.lots[0].qty)
		taken = append(taken, lot{take, it.lots[0].price})
		it.UsedCost += Money(take) * it.lots[0].price
		n -= take
		if it.lots[0].qty -= take; it.lots[0].qty == 0 {
			it.lots = it.lots[1:]
		}
	}
	return taken
}

func (it *Item) lose(n int) {
	taken := it.charge(n)
	it.LostCount += n
	for _, l := range taken {
		it.LostCost += Money(l.qty) * l.price
	}
	it.lostLots = append(it.lostLots, taken...)
}

func (s *State) applyReturn(e Entry) error {
	is := s.Issues[e.Issue]
	if is == nil || is.Open == 0 {
		return fmt.Errorf("issue #%d has nothing out", e.Issue)
	}
	if e.On < is.On {
		return fmt.Errorf("it was only issued on %s; the return cannot be dated %s", is.On, e.On)
	}
	if is.Unit != "" {
		status := map[string]string{Sharp: StatusReady, Dull: StatusDull, Broken: StatusScrapped, Lost: StatusLost}[e.Result]
		if status == "" {
			return errors.New("say how it came back: sharp, dull, broken or lost")
		}
		u, err := s.unit(is.Unit, StatusOut)
		if err != nil {
			return err
		}
		if e.Result == Dull || e.Result == Broken {
			u.wear()
		}
		is.Open = 0
		return u.move(status, e.On)
	}

	it, err := s.counted(is.Item)
	if err != nil {
		return err
	}
	b := e.Back
	if b == nil || b.Unused < 0 || b.Part < 0 || b.Spent < 0 || b.Lost < 0 {
		return errors.New("say how many pieces came back, and how")
	}
	total := b.Unused + b.Part + b.Spent + b.Lost
	if total < 1 || total > is.Open {
		return fmt.Errorf("this issue has %s out; the return adds up to %d", pieces(is.Open), total)
	}
	edges := 0
	if b.Part+b.Spent > 0 {
		if b.Edges == nil {
			return errors.New("count the edges really used; assuming all of them would make the cost per edge look too good")
		}
		edges = *b.Edges
	} else if b.Edges != nil && *b.Edges != 0 {
		return errors.New("no piece was used, so no edge was")
	}
	// A part-used piece has at least one edge used and one left. One drawn from
	// the part-used box had already lost an edge before this issue.
	fresh := it.Def.Edges
	if is.PartUsed {
		fresh--
	}
	if b.Part > 0 && fresh < 2 {
		return fmt.Errorf("a %s cannot come back part-used: it had only one edge left to use", it.Def.Code)
	}
	if most := b.Spent*fresh + b.Part*(fresh-1); edges < b.Part || edges > most {
		return fmt.Errorf("%d edges cannot be right: these pieces had between %d and %d to use", edges, b.Part, most)
	}

	is.Open -= total
	it.EdgesUsed += edges
	it.Part += b.Part
	if is.PartUsed {
		it.Part += b.Unused
		it.lostPart += b.Lost
		it.LostCount += b.Lost
	} else {
		it.Ready += b.Unused
		it.charge(b.Part + b.Spent)
		it.lose(b.Lost)
	}
	if most := it.Used * it.Def.Edges; it.EdgesUsed > most {
		return fmt.Errorf("that makes %d edges used out of only %d on every %s started so far; check the edge count", it.EdgesUsed, most, it.Def.Code)
	}
	return nil
}

func (s *State) applyRegrindOut(e Entry) error {
	if len(e.Units) == 0 {
		return errors.New("tick at least one dull tool")
	}
	for _, no := range e.Units {
		u, err := s.unit(no, StatusDull)
		if err != nil {
			return err
		}
		if u.WornOut() {
			return fmt.Errorf("%s has no regrind left (%d of %d done%s); scrap it", no, u.Regrinds(), u.Item.Def.MaxRegrinds, sizeNote(u))
		}
		if err := u.move(StatusGrinding, e.On); err != nil {
			return err
		}
		u.Vendor = e.Vendor
	}
	return nil
}

func sizeNote(u *Unit) string {
	if u.Size == nil {
		return ""
	}
	return fmt.Sprintf(", %s %s mm, limit %s mm", u.Item.Def.Measure, u.Size, u.Item.Def.MinSize)
}

func (s *State) applyRegrindIn(e Entry) error {
	u, err := s.unit(e.Unit, StatusGrinding)
	if err != nil {
		return err
	}
	if e.Cost == nil {
		return errors.New("give the cost of the regrind; type 0 only if it really cost nothing")
	}
	c := Cycle{Out: u.Since, In: e.On, Vendor: u.Vendor, Result: e.Result, Cost: *e.Cost, Size: e.Size}
	switch e.Result {
	case Reground:
		if u.Item.Def.Measure != "" {
			if e.Size == nil {
				return fmt.Errorf("measure the %s after the regrind; the operator sets the machine by it", u.Item.Def.Measure)
			}
			if *e.Size > *u.Size {
				return fmt.Errorf("%s was %s mm before the regrind; it cannot be %s mm now", u.No, u.Size, e.Size)
			}
			u.Size = e.Size
		} else if e.Size != nil {
			return fmt.Errorf("no size is kept for %s", u.Item.Def.Code)
		}
		u.sharp = true
		u.Cycles = append(u.Cycles, c)
		return u.move(StatusReady, e.On)
	case Rejected:
		c.Size = nil
		u.Cycles = append(u.Cycles, c)
		return u.move(StatusScrapped, e.On)
	}
	return errors.New("say if it was reground or rejected")
}

func (s *State) applyWriteOff(e Entry) error {
	if e.Result != Scrapped && e.Result != Lost {
		return errors.New("say if it is scrapped or lost")
	}
	if strings.TrimSpace(e.Note) == "" {
		return errors.New("say why it is written off")
	}
	if e.Unit != "" {
		u, err := s.unit(e.Unit, StatusReady, StatusDull, StatusGrinding)
		if err != nil {
			return err
		}
		return u.move(e.Result, e.On)
	}
	it, err := s.counted(e.Item)
	if err != nil {
		return err
	}
	if err := checkQty(e.Qty); err != nil {
		return err
	}
	box := &it.Ready
	if e.PartUsed {
		box = &it.Part
	}
	if e.Qty > *box {
		return fmt.Errorf("the crib has only %d of those", *box)
	}
	*box -= e.Qty
	switch {
	case e.PartUsed && e.Result == Lost:
		it.LostCount += e.Qty
		it.lostPart += e.Qty
	case e.PartUsed: // the cost was counted when the piece was started
	case e.Result == Lost:
		it.lose(e.Qty)
	default:
		it.charge(e.Qty)
	}
	return nil
}

func (s *State) applyFound(e Entry) error {
	u, err := s.unit(e.Unit, StatusLost)
	if err != nil {
		return err
	}
	switch e.Result {
	case Sharp:
		if !u.sharp {
			return fmt.Errorf("%s was dull when it was lost; book it as dull", u.No)
		}
		return u.move(StatusReady, e.On)
	case Dull:
		u.wear()
		return u.move(StatusDull, e.On)
	}
	return errors.New("say if it is sharp or dull")
}

func (s *State) applyCount(e Entry) error {
	it, err := s.counted(e.Item)
	if err != nil {
		return err
	}
	if e.Counted == nil || *e.Counted < 0 || *e.Counted > maxQty {
		return errors.New("type how many unused pieces you counted, 0 if none")
	}
	if !it.Received {
		return fmt.Errorf("receive %s with a price first; a count cannot say what they cost", it.Def.Code)
	}
	if it.Def.Edges > 1 {
		if e.CountedPart == nil || *e.CountedPart < 0 {
			return errors.New("type how many part-used pieces you counted, 0 if none")
		}
		extra := *e.CountedPart - it.Part
		if extra > it.lostPart {
			return fmt.Errorf("the log has %d part-used %s in the crib; more than that means one was handed in without a return, so book the return first", it.Part, it.Def.Code)
		}
		it.Part += extra
		it.lostPart -= extra
		it.LostCount -= extra
	}
	extra := *e.Counted - it.Ready
	it.Ready = *e.Counted
	if extra < 0 {
		it.lose(-extra)
		return nil
	}
	// Pieces that turn up were first of all the ones written down as lost.
	for extra > 0 && len(it.lostLots) > 0 {
		last := &it.lostLots[len(it.lostLots)-1]
		back := min(extra, last.qty)
		value := Money(back) * last.price
		it.Used, it.UsedCost = it.Used-back, it.UsedCost-value
		it.LostCount, it.LostCost = it.LostCount-back, it.LostCost-value
		it.lots = append([]lot{{back, last.price}}, it.lots...)
		extra -= back
		if last.qty -= back; last.qty == 0 {
			it.lostLots = it.lostLots[:len(it.lostLots)-1]
		}
	}
	if extra > 0 {
		it.lots = append(it.lots, lot{extra, it.LastPrice})
	}
	return nil
}
