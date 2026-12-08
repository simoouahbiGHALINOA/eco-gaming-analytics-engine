package main

import (
	"fmt"
	"log"

	"github.com/simoouahbiGHALINOA/eco-gaming-analytics-engine/internal/analyticsengine"
)

func main() {
	result, err := analyticsengine.Execute([]analyticsengine.Command{
		{ID: "primary", Action: "game-event", Priority: 5},
		{ID: "secondary", Action: "game-event", Priority: 2},
	})
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("Game operations: %v\n", result.Accepted)
}
