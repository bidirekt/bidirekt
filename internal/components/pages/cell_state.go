package pages

import "github.com/bidirekt/bidirekt/internal/model"

var cellStates = map[model.CellState]string{
	model.CellUpToDate:       "ok",
	model.CellBlocked:        "bad",
	model.CellReady:          "ready",
	model.CellNotAsked:       "none",
	model.CellDecommissioned: "decommissioned",
}

var cellStateValues = map[model.CellState]string{
	model.CellUpToDate:       "up-to-date",
	model.CellBlocked:        "blocked",
	model.CellReady:          "ready",
	model.CellNotAsked:       "not-asked",
	model.CellDecommissioned: "decommissioned",
}

// CellState is how the pages' templates name the state.
func CellState(state model.CellState) string {
	return cellStates[state]
}

// CellStateValue is how the API names the state.
func CellStateValue(state model.CellState) string {
	return cellStateValues[state]
}
