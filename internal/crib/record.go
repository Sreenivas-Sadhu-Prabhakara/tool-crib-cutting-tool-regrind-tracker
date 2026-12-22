package crib

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Record adds one entry to the log, if the log still makes sense with it, and
// returns the longer log with the state it leads to. The log passed in is not
// touched, so a refused or unsaved entry leaves nothing behind.
func Record(log []Entry, e Entry, now time.Time) ([]Entry, *State, error) {
	today := now.Format(dateLayout)
	e.Seq, e.At = len(log)+1, now.Format(time.RFC3339)
	for _, text := range []*string{&e.Reason, &e.Unit, &e.Job, &e.Vendor, &e.Note} {
		if *text = strings.TrimSpace(*text); len(*text) > 300 {
			return nil, nil, errors.New("one of the texts is over 300 characters")
		}
	}

	current, err := Effective(log)
	if err != nil {
		return nil, nil, err
	}
	var original *Entry
	for i := range current {
		if e.Corrects != 0 && current[i].Seq == e.Corrects {
			original = &current[i]
		}
	}
	if e.Corrects != 0 && original == nil {
		return nil, nil, fmt.Errorf("#%d is not an original entry; correct the original", e.Corrects)
	}
	if e.Void {
		if original == nil {
			return nil, nil, errors.New("choose the entry to cancel")
		}
		e = Entry{Seq: e.Seq, At: e.At, On: today, Kind: original.Kind, Corrects: e.Corrects, Void: true, Reason: e.Reason}
	}
	if e.Kind == KindCurrency || e.Kind == KindItem || e.Kind == KindOperator {
		e.On = today
	}
	if err := checkDate(e.On, today); err != nil {
		return nil, nil, err
	}
	if e.Kind == KindReceive && !e.Void {
		e.Units = nil
		if err := checkQty(e.Qty); err != nil {
			return nil, nil, err
		}
		if e.Units, err = numberTools(log, original, e); err != nil {
			return nil, nil, err
		}
	}

	longer := append(log[:len(log):len(log)], e)
	state, err := Replay(longer)
	var bad *ReplayError
	if errors.As(err, &bad) {
		if bad.Seq == e.Seq || bad.Seq == e.Corrects {
			return nil, nil, bad.Err
		}
		return nil, nil, fmt.Errorf("that would make entry #%d impossible (%v). Correct #%d first", bad.Seq, bad.Err, bad.Seq)
	}
	return longer, state, err
}

// numberTools gives every tool in a receipt its number. A number is etched on a
// shank, so it is never used twice, even after the receipt is cancelled, and a
// corrected receipt keeps the numbers it already gave out.
func numberTools(log []Entry, original *Entry, e Entry) ([]string, error) {
	state, err := Replay(log)
	if err != nil {
		return nil, err
	}
	it, err := state.item(e.Item)
	if err != nil || !it.Def.Numbered {
		return nil, err
	}
	if e.Qty > 500 {
		return nil, errors.New("receive at most 500 numbered tools at a time")
	}
	var numbers []string
	taken := map[string]bool{}
	for _, old := range log {
		for _, no := range old.Units {
			taken[no] = true
		}
		if original != nil && old.Item == e.Item && (old.Seq == original.Seq || old.Corrects == original.Seq) && len(old.Units) > len(numbers) {
			numbers = old.Units
		}
	}
	numbers = append([]string(nil), numbers[:min(len(numbers), e.Qty)]...)
	for n := 1; len(numbers) < e.Qty; n++ {
		if no := fmt.Sprintf("%s-%03d", it.Def.Code, n); !taken[no] {
			numbers = append(numbers, no)
		}
	}
	return numbers, nil
}

// Say tells the user what an entry just did, and what to look out for.
func (s *State) Say(e Entry) string {
	if e.Corrects != 0 {
		return fmt.Sprintf("Entry #%d is corrected; both lines stay in the history.", e.Corrects)
	}
	switch e.Kind {
	case KindReceive:
		msg := fmt.Sprintf("Received %d × %s %s = %s %s. Check that against the bill: the price is for one piece, not one box.",
			e.Qty, s.Currency, e.Price, s.Currency, Money(e.Qty)**e.Price)
		if len(e.Units) > 0 {
			msg += " Mark these numbers on the tools: " + strings.Join(e.Units, ", ") + "."
		}
		return msg
	case KindIssue:
		if u := s.unitByNo[e.Unit]; u != nil {
			return "Issued " + u.No + ". " + u.warning()
		}
	case KindRegrindIn:
		u := s.unitByNo[e.Unit]
		if e.Result == Rejected {
			return u.No + " is scrapped; the grinder's charge is in its cost."
		}
		if u.TooSmall() {
			return fmt.Sprintf("%s came back at %s mm, below the limit of %s mm. It cannot be issued; scrap it.", u.No, u.Size, u.Item.Def.MinSize)
		}
		return u.No + " is back on the shelf. " + u.warning()
	}
	return fmt.Sprintf("Saved as entry #%d: %s", e.Seq, s.Describe(e))
}

// warning is what the person setting the machine must know about a tool.
func (u *Unit) warning() string {
	d := u.Item.Def
	switch {
	case u.Regrinds() == 0:
		return ""
	case u.Size == nil:
		return fmt.Sprintf("Reground %s and no size is kept: measure it before use.", plural(u.Regrinds(), "time", "times"))
	case *u.Size == *d.NewSize:
		return ""
	}
	return fmt.Sprintf("Its %s is %s mm now, not %s mm: set the machine offset to match.", d.Measure, u.Size, d.NewSize)
}
