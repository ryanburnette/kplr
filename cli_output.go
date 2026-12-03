package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/lipgloss/table"
)

const statusLine = "%s  %s  %s\n"

func writeStatus(output io.Writer, label, message string) error {
	style := lipgloss.NewRenderer(output).NewStyle().Bold(true)
	color := lipgloss.Color("6")
	if label == "error" {
		color = lipgloss.Color("1")
	}
	_, err := fmt.Fprintf(output, statusLine, style.Render("kplr"), style.Foreground(color).Render(label), displayText(message))
	return err
}

type cliTable struct {
	rows [][]string
}

func (t *cliTable) row(cells ...string) {
	for i, cell := range cells {
		cells[i] = displayText(cell)
	}
	t.rows = append(t.rows, cells)
}

func (t *cliTable) write(output io.Writer, command, location string, headers ...string) error {
	style := lipgloss.NewRenderer(output).NewStyle()
	accent := style.Bold(true).Foreground(lipgloss.Color("6"))
	grid := table.New().
		Border(lipgloss.NormalBorder()).
		BorderTop(false).BorderBottom(false).BorderLeft(false).BorderRight(false).
		BorderColumn(false).
		Headers(headers...).
		Rows(t.rows...).
		StyleFunc(func(row, column int) lipgloss.Style {
			cell := style
			if column > 0 {
				cell = cell.PaddingLeft(3)
			}
			if row == table.HeaderRow {
				return cell.Inherit(accent)
			}
			if column == 1 {
				switch t.rows[row][column] {
				case "missing", "unavailable":
					return cell.Foreground(lipgloss.Color("3"))
				case "present", "found", "selected ro", "selected rw":
					return cell.Foreground(lipgloss.Color("2"))
				}
			}
			return cell
		})
	lines := strings.Split(grid.String(), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}
	_, err := fmt.Fprintf(output, "%s  %s\n\n%s\n", accent.Render("kplr "+command), displayText(location), strings.Join(lines, "\n"))
	return err
}

// Keep input on one line and prevent untrusted text from sending terminal commands.
func displayText(value string) string {
	if strings.IndexFunc(value, func(r rune) bool { return !unicode.IsPrint(r) }) < 0 {
		return value
	}
	quoted := strconv.Quote(value)
	return quoted[1 : len(quoted)-1]
}
