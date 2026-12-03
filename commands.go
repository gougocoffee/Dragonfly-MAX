/*
 _____               _____
|_   _| __ _   _  __|_   _|__ _ __ ___  _ __ ___
  | || '__| | | | |/ _ \| |/ _ \ '_ ` _ \| '_ ` _ \| | | | | | | | | | | | | | |
  | || | | | |_| |  __/| | | | '__/ _` | | | | | | | | | | | | | | | | | | |
  |_||_|   \__,_|\__, |_| |_| |_| | (_| | (_) | | | | | | | | | | | | | | | |
                    |___/
*/

package main

import (
	"sort"
	"strings"
	"time"

	"github.com/df-mc/dragonfly/server"
	"github.com/df-mc/dragonfly/server/cmd"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/permission"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/world"
)

func registerCommands(srv *server.Server) {
	cmd.Register(cmd.New("about", "core version and info", nil, aboutCmd{}))
	cmd.Register(cmd.New("weather", "clear, rain or thunder", nil, weatherCmd{srv: srv}))
	cmd.Register(cmd.New("time", "set the time of day", nil, timeCmd{srv: srv}))
	cmd.Register(cmd.New("gamemode", "change a game mode", []string{"gm"}, gmCmd{srv: srv}))
	cmd.Register(cmd.New("tp", "teleport to a player", nil, tpCmd{srv: srv}))
	cmd.Register(cmd.New("give", "give an item to a player", nil, giveCmd{srv: srv}))
	cmd.Register(cmd.New("op", "grant operator", nil, opCmd{srv: srv}))
	cmd.Register(cmd.New("deop", "revoke operator", nil, deopCmd{srv: srv}))
	cmd.Register(cmd.New("permission", "view or set a player role", []string{"perm", "setperm"},
		permissionListCmd{srv: srv}, permissionSetCmd{srv: srv}))
	cmd.Register(cmd.New("ability", "toggle a custom-role ability", []string{"abilities"}, abilityCmd{srv: srv}))
}

// allowOperator returns true for the console, and for players with the
// operator commands ability.
func allowOperator(src cmd.Source) bool {
	p, ok := src.(*player.Player)
	return !ok || p.IsOp()
}

type aboutCmd struct{}

func (aboutCmd) Run(_ cmd.Source, out *cmd.Output, _ *world.Tx) {
	out.Printf("§aDragonfly MAX§r by TrueTemm — multiversion Bedrock %s", bedrockRange)
	out.Printf("Build %s", buildStamp())
}

type weatherCmd struct {
	srv  *server.Server
	Type string `cmd:"type"`
}

func (c weatherCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c weatherCmd) Run(_ cmd.Source, out *cmd.Output, tx *world.Tx) {
	w := tx.World()
	switch strings.ToLower(c.Type) {
	case "clear", "sun":
		w.StopThundering()
		w.StopRaining()
	case "rain":
		w.StartRaining(time.Hour)
	case "thunder", "storm":
		w.StartThundering(time.Hour)
	default:
		out.Errorf("weather: clear, rain or thunder")
		return
	}
	out.Printf("weather set to %s", c.Type)
}

type timeCmd struct {
	srv  *server.Server
	Set  string `cmd:"ticks"`
}

func (c timeCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c timeCmd) Run(_ cmd.Source, out *cmd.Output, tx *world.Tx) {
	t, ok := parseTicks(strings.TrimPrefix(c.Set, "set "))
	if !ok {
		out.Errorf("time: day, noon, night, midnight or ticks")
		return
	}
	tx.World().SetTime(t)
	out.Printf("time set to %s", c.Set)
}

type gmCmd struct {
	srv    *server.Server
	Mode   string               `cmd:"mode"`
	Target cmd.Optional[string] `cmd:"player"`
}

func (c gmCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c gmCmd) Run(src cmd.Source, out *cmd.Output, tx *world.Tx) {
	mode, ok := gameModeByName(c.Mode)
	if !ok {
		out.Errorf("game mode: survival, creative, adventure or spectator")
		return
	}
	if name, given := c.Target.Load(); given {
		for other := range c.srv.Players(tx) {
			if strings.EqualFold(other.Name(), name) {
				other.SetGameMode(mode)
				out.Printf("game mode set for %s", other.Name())
				return
			}
		}
		out.Errorf("player %s not found", name)
		return
	}
	p, ok := src.(*player.Player)
	if !ok {
		out.Errorf("name a player to change")
		return
	}
	p.SetGameMode(mode)
	out.Printf("game mode set")
}

type tpCmd struct {
	srv    *server.Server
	Target string `cmd:"player"`
}

func (c tpCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c tpCmd) Run(src cmd.Source, out *cmd.Output, tx *world.Tx) {
	p, ok := src.(*player.Player)
	if !ok {
		out.Errorf("only a player can use this")
		return
	}
	for other := range c.srv.Players(tx) {
		if strings.EqualFold(other.Name(), c.Target) {
			p.Teleport(other.Position())
			out.Printf("teleported to %s", other.Name())
			return
		}
	}
	out.Errorf("player %s not found", c.Target)
}

type opCmd struct {
	srv    *server.Server
	Target string `cmd:"player"`
}

func (c opCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c opCmd) Run(src cmd.Source, out *cmd.Output, tx *world.Tx) {
	name := strings.TrimSpace(c.Target)
	if name == "" {
		out.Error("用法: /op <玩家名>")
		return
	}
	if err := c.srv.SetPermission(name, permission.NewRole(permission.LevelOperator)); err != nil {
		out.Errorf("保存权限失败: %v", err)
		return
	}
	c.notifyOnline(tx, name, "§aYou have been granted operator rights.")
	out.Printf("已将 %v 设为操作员", name)
}

type deopCmd struct {
	srv    *server.Server
	Target string `cmd:"player"`
}

func (c deopCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c deopCmd) Run(_ cmd.Source, out *cmd.Output, tx *world.Tx) {
	name := strings.TrimSpace(c.Target)
	if name == "" {
		out.Error("用法: /deop <玩家名>")
		return
	}
	if err := c.srv.SetPermission(name, permission.NewRole(permission.LevelMember)); err != nil {
		out.Errorf("保存权限失败: %v", err)
		return
	}
	out.Printf("已将 %v 设为成员", name)
}

type permissionListCmd struct {
	srv *server.Server
}

func (c permissionListCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c permissionListCmd) Run(_ cmd.Source, out *cmd.Output, _ *world.Tx) {
	store := c.srv.Permissions()
	roles := store.Snapshot()
	names := make([]string, 0, len(roles))
	for name := range roles {
		names = append(names, name)
	}
	sort.Strings(names)
	out.Printf("默认角色: %v（权限文件 %v）", store.Default().Level.Name(), store.Path())
	if len(names) == 0 {
		out.Printf("还没有单独设置过玩家角色")
		return
	}
	for _, name := range names {
		role := roles[name]
		line := name + ": " + role.Level.Name()
		if role.Level == permission.LevelCustom {
			line += " [" + strings.Join(role.Abilities().Names(), ",") + "]"
		}
		out.Printf("%v", line)
	}
}

type permissionSetCmd struct {
	srv    *server.Server
	Target string `cmd:"player"`
	Level  string `cmd:"level"`
}

func (c permissionSetCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c permissionSetCmd) Run(_ cmd.Source, out *cmd.Output, tx *world.Tx) {
	name := strings.TrimSpace(c.Target)
	level, ok := permission.ParseLevel(c.Level)
	if name == "" || !ok {
		out.Error("用法: /permission <玩家名> <visitor|member|operator|custom>")
		return
	}
	role := permission.NewRole(level)
	if level == permission.LevelCustom {
		if current := c.srv.Permissions().Role(name); current.Level == permission.LevelCustom {
			role.Custom = current.Custom
		}
	}
	if err := c.srv.SetPermission(name, role); err != nil {
		out.Errorf("保存权限失败: %v", err)
		return
	}
	out.Printf("已将 %v 设为%v", name, level.Name())
}

type abilityCmd struct {
	srv     *server.Server
	Target  string `cmd:"player"`
	Ability string `cmd:"ability"`
	State   string `cmd:"state"`
}

func (c abilityCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c abilityCmd) Run(_ cmd.Source, out *cmd.Output, _ *world.Tx) {
	name := strings.TrimSpace(c.Target)
	ability, ok := permission.ParseAbility(c.Ability)
	state, stateOK := parseOnOff(c.State)
	if name == "" || !ok || !stateOK {
		out.Error("用法: /ability <玩家名> <build|mine|doors|containers|attackplayers|attackmobs|op|invisible|teleport> <on|off>")
		return
	}
	role := c.srv.Permissions().Role(name)
	abilities := role.Abilities()
	if state {
		abilities |= ability
	} else {
		abilities &^= ability
	}
	role = permission.Role{Level: permission.LevelCustom, Custom: abilities}
	if err := c.srv.SetPermission(name, role); err != nil {
		out.Errorf("保存权限失败: %v", err)
		return
	}
	stateName := "关闭"
	if state {
		stateName = "开启"
	}
	out.Printf("已为 %v %v能力「%v」，当前角色: 自定义", name, stateName, c.Ability)
}

func parseOnOff(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "on", "true", "yes", "1", "开", "开启", "启用":
		return true, true
	case "off", "false", "no", "0", "关", "关闭", "禁用":
		return false, true
	}
	return false, false
}

func (c opCmd) notifyOnline(tx *world.Tx, name, msg string) {
	for other := range c.srv.Players(tx) {
		if strings.EqualFold(other.Name(), name) {
			other.Message(msg)
			return
		}
	}
}

type itemName string

func (itemName) Type() string                { return "item" }
func (itemName) Options(cmd.Source) []string { return itemOptions }

var itemOptions = loadItemOptions()

func loadItemOptions() []string {
	seen := map[string]bool{}
	var out []string
	for _, it := range world.Items() {
		n, _ := it.EncodeItem()
		n = strings.TrimPrefix(n, "minecraft:")
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

type giveCmd struct {
	srv    *server.Server
	Item   itemName             `cmd:"item"`
	Count  cmd.Optional[int]    `cmd:"count"`
	Target cmd.Optional[string] `cmd:"player"`
}

func (c giveCmd) Allow(src cmd.Source) bool { return allowOperator(src) }

func (c giveCmd) Run(src cmd.Source, out *cmd.Output, tx *world.Tx) {
	name := strings.ToLower(strings.TrimPrefix(string(c.Item), "minecraft:"))
	it, ok := world.ItemByName("minecraft:"+name, 0)
	if !ok {
		out.Errorf("unknown item: %s", name)
		return
	}
	count := 1
	if n, given := c.Count.Load(); given && n > 0 {
		count = n
	}
	target, ok := c.giveTarget(src, tx)
	if !ok {
		out.Errorf("name a player to give to")
		return
	}
	if _, err := target.Inventory().AddItem(item.NewStack(it, count)); err != nil {
		out.Errorf("%s has no room", target.Name())
		return
	}
	out.Printf("gave %d x %s to %s", count, name, target.Name())
}

func (c giveCmd) giveTarget(src cmd.Source, tx *world.Tx) (*player.Player, bool) {
	if name, given := c.Target.Load(); given {
		for other := range c.srv.Players(tx) {
			if strings.EqualFold(other.Name(), name) {
				return other, true
			}
		}
		return nil, false
	}
	p, ok := src.(*player.Player)
	return p, ok
}

func gameModeByName(name string) (world.GameMode, bool) {
	switch strings.ToLower(name) {
	case "survival", "s", "0":
		return world.GameModeSurvival, true
	case "creative", "c", "1":
		return world.GameModeCreative, true
	case "adventure", "a", "2":
		return world.GameModeAdventure, true
	case "spectator", "sp", "3":
		return world.GameModeSpectator, true
	}
	return nil, false
}
