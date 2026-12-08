package analyticsengine

import (
	"errors"
	"sort"
)

var ErrInvalidCommand = errors.New("command id and action are required")

type Command struct {
	ID       string
	Action   string
	Priority int
}

type Result struct {
	Accepted []Command
	Rejected []Command
}

func Execute(commands []Command) (Result, error) {
	result := Result{}
	seen := make(map[string]bool)
	for _, command := range commands {
		if command.ID == "" || command.Action == "" {
			return Result{}, ErrInvalidCommand
		}
		if seen[command.ID] {
			result.Rejected = append(result.Rejected, command)
			continue
		}
		seen[command.ID] = true
		result.Accepted = append(result.Accepted, command)
	}
	sort.SliceStable(result.Accepted, func(i, j int) bool {
		if result.Accepted[i].Priority == result.Accepted[j].Priority {
			return result.Accepted[i].ID < result.Accepted[j].ID
		}
		return result.Accepted[i].Priority > result.Accepted[j].Priority
	})
	return result, nil
}
