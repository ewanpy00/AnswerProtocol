package dispatch

import "fmt"

// Handlers of the quest system. The system decides what happens; the replies,
// events and log records are made here.

func handleQuest(c *connection, args string) (string, error) {
	if args == "" {
		return "", ErrBadSyntax
	}
	room, _, err := c.currentRoom()
	if err != nil {
		return "", err
	}
	name := c.session.Name()
	info, err := c.router.quests.Request(name, room, args)
	if err != nil {
		return "", err
	}
	c.router.log.Info("quest_"+info.Status, c.fields("quest", info.ID, "progress", info.Progress)...)
	if info.RewardItem != "" {
		c.router.log.Info("item_rewarded", c.fields("quest", info.ID, "item", info.RewardItem)...)
		c.after = append(c.after, func() {
			c.router.hub.Send(name, fmt.Sprintf("EVT QUEST COMPLETE %s reward=%s", info.ID, info.RewardItem))
		})
	}
	return toJSON(info)
}

func handleQuests(c *connection, args string) (string, error) {
	if args != "" {
		return "", ErrBadSyntax
	}
	return toJSON(c.router.quests.List(c.session.Name()))
}

// reportProgress tells a player about quest objectives that changed.
func (c *connection) reportProgress(player string) {
	for _, u := range c.router.quests.Refresh(player) {
		c.router.log.Info("quest_progress", "player", player, "quest", u.ID, "progress", u.Progress)
		line := fmt.Sprintf("EVT QUEST PROGRESS %s %s", u.ID, u.Progress)
		c.after = append(c.after, func() { c.router.hub.Send(player, line) })
	}
}
