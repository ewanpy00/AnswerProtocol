package world

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"

	"gopkg.in/yaml.v3"
)

// file is the YAML layout of a world file. Keys of the maps are the short keys
// that the rest of the file uses to refer to each entry.
type file struct {
	World     meta                `yaml:"world"`
	Locations map[string]location `yaml:"locations"`
	Items     map[string]itemDef  `yaml:"items"`
	NPCs      map[string]npcDef   `yaml:"npcs"`
	Quests    map[string]questDef `yaml:"quests"`
}

type meta struct {
	Name    string `yaml:"name"`
	Start   string `yaml:"start"`
	Respawn string `yaml:"respawn"`
}

type location struct {
	Name        string            `yaml:"name"`
	Description string            `yaml:"description"`
	Exits       map[string]string `yaml:"exits"`
	// Items and NPCs are keys of item and NPC types. A key that appears twice
	// spawns two instances.
	Items []string `yaml:"items"`
	NPCs  []string `yaml:"npcs"`
}

type itemDef struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	// Obtainable items spawn in rooms. The others exist only once a quest
	// hands them out as a reward.
	Obtainable bool `yaml:"obtainable"`
	// AttackBonus is added to the holder's damage, Heal is restored by USE.
	AttackBonus int `yaml:"attack_bonus"`
	Heal        int `yaml:"heal"`
}

type npcDef struct {
	Name        string   `yaml:"name"`
	Description string   `yaml:"description"`
	Role        string   `yaml:"role"`
	Dialogue    []string `yaml:"dialogue"`
	Stats       npcStats `yaml:"stats"`
	// Heals marks an NPC that restores a player's HP on TALK.
	Heals bool `yaml:"heals"`
}

type npcStats struct {
	HP     int `yaml:"hp"`
	Attack int `yaml:"attack"`
	// Initiative is added to the enemy's roll for who strikes first.
	Initiative int `yaml:"initiative"`
}

type questDef struct {
	Name        string       `yaml:"name"`
	Giver       string       `yaml:"giver"`
	Description string       `yaml:"description"`
	Objective   objectiveDef `yaml:"objective"`
	Reward      string       `yaml:"reward"`
}

type objectiveDef struct {
	Type  string `yaml:"type"`
	Item  string `yaml:"item"`
	Count int    `yaml:"count"`
	NPC   string `yaml:"npc"`
	To    string `yaml:"to"`
}

// Load reads, validates and builds the world in the YAML file at path.
func Load(path string) (*World, error) {
	data, err := os.ReadFile(path) //nolint:gosec // The path comes from the operator's command line.
	if err != nil {
		return nil, fmt.Errorf("world: %w", err)
	}
	w, err := Parse(data)
	if err != nil {
		return nil, fmt.Errorf("world %s: %w", path, err)
	}
	return w, nil
}

// Parse validates and builds a world from YAML. Unknown fields are errors, so
// a misspelt key does not go unnoticed.
func Parse(data []byte) (*World, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f file
	if err := dec.Decode(&f); err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("empty world file")
		}
		return nil, err
	}
	if err := validate(&f); err != nil {
		return nil, err
	}
	return build(&f), nil
}
