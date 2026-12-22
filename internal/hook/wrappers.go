package hook

import (
	"slices"
	"strings"
)

// wrapperSpec lists the options of a command wrapper that take a separate value.
type wrapperSpec struct {
	shortArg string
	longArg  []string
}

var commandWrappers = map[string]wrapperSpec{
	"timeout":  {shortArg: "sk", longArg: []string{"--signal", "--kill-after"}},
	"gtimeout": {shortArg: "sk", longArg: []string{"--signal", "--kill-after"}},
	"nice":     {shortArg: "n", longArg: []string{"--adjustment"}},
	"stdbuf":   {shortArg: "ioe", longArg: []string{"--input", "--output", "--error"}},
	"xargs": {shortArg: "adEIJLnPRSs", longArg: []string{
		"--arg-file", "--delimiter", "--max-args", "--max-procs", "--max-chars", "--process-slot-var",
	}},
	"sudo": {shortArg: "ughpCrtUDRT", longArg: []string{
		"--user", "--group", "--host", "--prompt", "--close-from", "--role", "--type", "--other-user", "--chdir",
		"--chroot", "--command-timeout",
	}},
}

// resolveLong expands a unique prefix of an option that takes a value. A valid
// abbreviation of any other option cannot also be a prefix of one of these.
func (s wrapperSpec) resolveLong(option string) string {
	if slices.Contains(s.longArg, option) {
		return option
	}
	match, count := option, 0
	for _, long := range s.longArg {
		if strings.HasPrefix(long, option) {
			match = long
			count++
		}
	}
	if count != 1 {
		return option
	}
	return match
}

// skipWrapperOptions returns the arguments after a wrapper's options, and the
// directory the wrapper changes to, if any.
func skipWrapperOptions(name string, spec wrapperSpec, args []string) (rest []string, chdir string) {
	i := 0
	for i < len(args) && len(args[i]) > 1 && args[i][0] == '-' {
		a := args[i]
		i++
		if a == "--" {
			break
		}
		var option, value string
		if strings.HasPrefix(a, "--") {
			var attached bool
			option, value, attached = strings.Cut(a, "=")
			option = spec.resolveLong(option)
			if !attached && slices.Contains(spec.longArg, option) && i < len(args) {
				value = args[i]
				i++
			}
		} else {
			for j := 1; j < len(a); j++ {
				if strings.IndexByte(spec.shortArg, a[j]) < 0 {
					continue
				}
				option, value = "-"+a[j:j+1], a[j+1:]
				if value == "" && i < len(args) {
					value = args[i]
					i++
				}
				break
			}
		}
		if name == "sudo" && (option == "-D" || option == "--chdir") {
			chdir = value
		}
	}
	rest = args[i:]
	// timeout takes its duration before the command.
	if strings.HasSuffix(name, "timeout") && len(rest) > 0 {
		rest = rest[1:]
	}
	return rest, chdir
}
