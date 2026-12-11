package cli

import (
	"embed"
	"os"
)

//go:embed text/completions.*
var completionScripts embed.FS

func completions(args []string) {
	if len(args) == 0 {
		fail("completions requires a shell argument (bash, zsh, fish, nu, yash)")
	}
	if isHelp(args[0]) {
		help()
		return
	}
	script, err := completionScripts.ReadFile("text/completions." + args[0])
	if err != nil {
		fail("unknown shell \"%s\" (valid: bash, zsh, fish, nu, yash)", args[0])
	}
	os.Stdout.Write(append(script, '\n'))
}
