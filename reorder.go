package main

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

// Reordering by drag and drop shows the order to come while the drag
// goes on: the cards dragged take the place they would be dropped at, and
// the others glide out of their way (the grid animates their moves).

// dropSpot is where cards dragged over the grid would go: before or
// after the card they are over.
type dropSpot struct {
	ID    string
	After bool
}

// initReorder makes the signals of the drag and the order displayed.
func (a *app) initReorder() {
	a.dragIDs = ui.NewSignalFunc[[]string](nil, slices.Equal)
	a.dropAt = ui.NewSignal(dropSpot{})
	a.displayed = ui.NewMemoFunc(func() []Item {
		shown := a.shownMemo.Get()
		ids, at := a.dragIDs.Get(), a.dropAt.Get()
		if len(ids) == 0 || at.ID == "" {
			return shown
		}
		return reordered(shown, ids, at)
	}, slices.Equal)
}

// reordered moves the items of ids before or after at.ID.
func reordered(items []Item, ids []string, at dropSpot) []Item {
	var moving, rest []Item
	for _, it := range items {
		if slices.Contains(ids, it.ID) {
			moving = append(moving, it)
		} else {
			rest = append(rest, it)
		}
	}
	if len(moving) == 0 {
		return items
	}
	i := slices.IndexFunc(rest, func(it Item) bool { return it.ID == at.ID })
	if i < 0 {
		return items
	}
	if at.After {
		i++
	}
	return slices.Concat(rest[:i], moving, rest[i:])
}

// dragOver follows cards dragged over the card of target: dragged
// forward, they go after it, backward before it, so that the card under
// the pointer is then theirs, and the order holds still.
func (a *app) dragOver(ids []string, target string) {
	if slices.Contains(ids, target) {
		return
	}
	a.dragIDs.Set(ids)
	shown := a.displayed.Peek()
	from := slices.IndexFunc(shown, func(it Item) bool { return slices.Contains(ids, it.ID) })
	to := slices.IndexFunc(shown, func(it Item) bool { return it.ID == target })
	if from < 0 || to < 0 {
		return
	}
	a.dropAt.Set(dropSpot{ID: target, After: from < to})
}

// isDragged tells whether the card of id is one being dragged over the
// grid, which shows faded at the place it would go.
func (a *app) isDragged(id string) bool {
	return a.dropAt.Get().ID != "" && slices.Contains(a.dragIDs.Get(), id)
}

// dropHere makes the order displayed the manual order.
func (a *app) dropHere() {
	at := a.dropAt.Peek()
	ids := a.dragIDs.Peek()
	a.endDrag()
	if at.ID == "" || len(ids) == 0 {
		return
	}
	order := reordered(ui.Untrack(a.shown), ids, at)
	a.change(true, func(sp *Space) {
		for i, it := range order {
			if p := sp.item(it.ID); p != nil {
				p.Order = float64(i)
			}
		}
	})
	a.sortBy.Set("manual")
}

// endDrag puts the order back as it is, as a drag ends elsewhere.
func (a *app) endDrag() {
	a.dragIDs.Set(nil)
	a.dropAt.Set(dropSpot{})
}
