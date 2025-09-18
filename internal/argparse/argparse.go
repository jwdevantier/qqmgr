// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package argparse

import (
	"bytes"
	"fmt"
	"github.com/google/shlex"
	"strings"
	"text/template"
)

// Split array of strings into command-line args. Uses shlex to respect quoted strings
func SplitCmdArgs(parts []string) []string {
	var result []string
	for _, part := range parts {
		args, err := shlex.Split(part)
		if err != nil {
			args = strings.Fields(part)
		}
		result = append(result, args...)
	}
	return result
}

func RenderStrings(strs []string, env map[string]any) ([]string, error) {
	var result = make([]string, len(strs))
	tpl := template.New("cmd").Option("missingkey=error")

	for i, str := range strs {
		// loop over val itself
		prev := ""
		val := str
		for prev != val {
			var buf bytes.Buffer
			tpl, err := tpl.Parse(val)
			if err != nil {
				break // allow strings which go templating would not like
			}

			err = tpl.Execute(&buf, env)
			if err != nil {
				return nil, fmt.Errorf("failed expanding cmd[%d] '%s' -> ... -> '%s': %w", i, str, val, err)
			}

			prev = val
			val = buf.String()
		}
		result[i] = val
	}

	return result, nil
}
