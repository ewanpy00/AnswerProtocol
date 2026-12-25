package main

import (
	"fmt"
	"strings"

	"github.com/ewanpy00/AnswerProtocol/client/protocol"
)

// combatReply holds the fields of the ATTACK, STATUS, REST and USE responses.
// Only those of the RFC can be expected from other servers, so every extension
// is optional.
type combatReply struct {
	AttackerHP *int `json:"attacker_hp"`
	TargetHP   int  `json:"target_hp"`
	Damage     int  `json:"damage"`
	HP         *int `json:"hp"`
	MaxHP      int  `json:"max_hp"`
	Status     string

	Target        string
	CounterDamage int `json:"counter_damage"`
	Critical      bool
	Used          string
	Room          string
}

// renderCombat turns a combat response into text. It reports false for any
// other JSON object.
func renderCombat(resp protocol.Response) (string, bool) {
	var r combatReply
	if resp.JSON(&r) != nil {
		return "", false
	}
	var parts []string
	switch {
	case r.AttackerHP != nil:
		if r.Damage > 0 {
			hit := "You hit"
			if r.Critical {
				hit = "Critical hit! You hit"
			}
			parts = append(parts, fmt.Sprintf("%s for %d (enemy HP %d).", hit, r.Damage, r.TargetHP))
		}
		if r.CounterDamage > 0 {
			parts = append(parts, fmt.Sprintf("You take %d damage.", r.CounterDamage))
		}
		parts = append(parts, fmt.Sprintf("Your HP: %d.", *r.AttackerHP))
	case r.HP != nil:
		if r.Used != "" {
			parts = append(parts, "You use "+r.Used+".")
		}
		if r.CounterDamage > 0 {
			parts = append(parts, fmt.Sprintf("You take %d damage.", r.CounterDamage))
		}
		health := fmt.Sprintf("HP %d/%d, %s", *r.HP, r.MaxHP, r.Status)
		if r.Target != "" {
			health += " with " + r.Target
		}
		parts = append(parts, health+".")
	default:
		return "", false
	}
	switch r.Status {
	case "victory":
		parts = append(parts, "Victory!")
	case "fled":
		parts = append(parts, "You got away.")
	case "defeated":
		parts = append(parts, "You were defeated.")
		if r.Room != "" {
			parts = append(parts, "You wake up in "+r.Room+".")
		}
	}
	return strings.Join(parts, " "), true
}

// renderCombatEvent turns the data of EVT ROOM COMBAT into one line. It reports
// false for a format it does not know.
func renderCombatEvent(data string) (string, bool) {
	f := strings.Fields(data)
	if len(f) == 0 {
		return "", false
	}
	switch kind, args := f[0], f[1:]; {
	case kind == "ATTACK" && len(args) == 4:
		return fmt.Sprintf("* %s hits %s for %s (HP %s)", args[0], args[1], args[2], args[3]), true
	case kind == "COUNTER" && len(args) == 4:
		return fmt.Sprintf("* %s hits %s for %s (HP %s)", args[0], args[1], args[2], args[3]), true
	case kind == "DEFEND" && len(args) == 2:
		return fmt.Sprintf("* %s blocks against %s", args[0], args[1]), true
	case kind == "FLEE" && len(args) == 2:
		return fmt.Sprintf("* %s flees from %s", args[0], args[1]), true
	case kind == "VICTORY" && len(args) == 2:
		return fmt.Sprintf("* %s defeated %s", args[0], args[1]), true
	case kind == "DEATH" && len(args) == 2:
		return fmt.Sprintf("* %s was defeated by %s", args[0], args[1]), true
	case kind == "SPAWN" && len(args) == 1:
		return "* " + args[0] + " appears", true
	}
	return "", false
}
