package dispatch

import "strings"

// Command is a parsed command line.
type Command struct {
	// Name is the command word in upper case.
	Name string
	// Args is the rest of the line with its inner spacing intact, so that
	// multi-word names and chat messages survive.
	Args string
}

// Parse splits a line into a command and its arguments.
func Parse(line string) (Command, error) {
	line = strings.Trim(line, " ")
	if line == "" {
		return Command{}, ErrBadSyntax
	}
	name, args, _ := strings.Cut(line, " ")
	// RFC: command-name = 1*ALPHA. Checking before ToUpper keeps non-ASCII
	// letters that upper-case to ASCII from matching a command.
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return Command{}, ErrUnknownCommand
		}
	}
	return Command{Name: strings.ToUpper(name), Args: strings.TrimLeft(args, " ")}, nil
}
