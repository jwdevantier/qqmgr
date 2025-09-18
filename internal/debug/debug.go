// SPDX-License-Identifier: GPL-3.0-or-later
// SPDX-FileCopyrightText: 2025 Jesper Devantier <jwd@defmacro.it>
package debug

import (
	"fmt"
	"log"
)

var VerboseLevel int

func IsInfo() bool {
	return VerboseLevel >= 1
}

func IsDebug() bool {
	return VerboseLevel >= 2
}

func IsTrace() bool {
	return VerboseLevel >= 3
}

func Info(s string, args ...any) {
	if VerboseLevel >= 1 {
		fmt.Printf(s, args...)
	}
}

func Dbg(s string, args ...any) {
	if VerboseLevel >= 2 {
		fmt.Printf(s, args...)
	}
}

func Trace(s string, args ...any) {
	if VerboseLevel >= 3 {
		log.Printf(s, args...)
	}
}

func init() {
	log.SetFlags(log.Lshortfile)
}
