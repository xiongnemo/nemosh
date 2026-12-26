package applets

import (
	"fmt"
	"strings"
)

// printAll is -p: every macro, then every target with its prerequisites and commands.
func (m *maker) printAll() {
	for _, macro := range m.macroOrder {
		fmt.Fprintf(m.stdout, "%s = %s\n", macro.name, macro.value)
	}
	fmt.Fprintln(m.stdout)
	for _, name := range m.nameOrder {
		title := name.name + ":"
		if name == m.first {
			title = "# default target\n" + title
		}
		if name.double {
			title += ":"
		}
		var needs, commands strings.Builder
		for index, rule := range name.rules {
			for _, need := range rule.needs {
				needs.WriteString(" " + need.name)
			}
			for _, command := range rule.commands {
				commands.WriteString("\t" + command.text + "\n")
			}
			if name.double && index+1 < len(name.rules) {
				fmt.Fprintf(m.stdout, "%s%s\n%s\n", title, needs.String(), commands.String())
				needs.Reset()
				commands.Reset()
			}
		}
		fmt.Fprintf(m.stdout, "%s%s\n%s\n", title, needs.String(), commands.String())
	}
}
