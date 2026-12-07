// Package demoworld is a small built-in world for the integration tests and
// for "-world demo". It is not the deliverable world.
package demoworld

import "github.com/ewanpy00/AnswerProtocol/server/world"

const source = `
world: {name: "Demo", start: square, respawn: square}
locations:
  square:
    name: "Village Square"
    description: "A bustling square with cobblestone paths."
    exits: {north: tavern, east: market}
    npcs: [guard]
  tavern:
    name: "The Prancing Pony"
    description: "A cozy tavern filled with warmth."
    exits: {south: square, east: garden}
  garden:
    name: "Herb Garden"
    description: "Rows of fragrant herbs behind the tavern."
    exits: {west: tavern, south: market}
    items: [herbs]
  market:
    name: "Market"
    description: "Stalls piled with goods."
    exits: {north: garden, west: square}
    items: [bread]
items:
  herbs: {name: "Healing Herbs", description: "Fresh herbs.", obtainable: true}
  bread: {name: "Loaf of Bread", description: "A loaf.", obtainable: true, heal: 20}
npcs:
  guard:
    name: "Village Guard"
    description: "A guard."
    role: dialogue
    dialogue: ["Stay safe, traveler."]
`

// New returns a fresh demo world.
func New() *world.World {
	w, err := world.Parse([]byte(source))
	if err != nil {
		panic("demoworld: " + err.Error())
	}
	return w
}
