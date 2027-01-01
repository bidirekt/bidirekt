package breakreport

import "embed"

const Stylesheet = "break_report.css"

// PageFiles hold the "break_report" template, drawn over a CounterpartResult, and its stylesheet.
//
//go:embed break_report.html break_report.css
var PageFiles embed.FS
