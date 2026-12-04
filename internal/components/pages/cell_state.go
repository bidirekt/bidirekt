package pages

import "github.com/bidirekt/bidirekt/internal/model"

var cellStates = map[model.CellState]string{
	model.CellUpToDate: "ok",
	model.CellBlocked:  "bad",
	model.CellReady:    "ready",
	model.CellNotAsked: "none",
}

func CellState(state model.CellState) string {
	return cellStates[state]
}
