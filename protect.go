package main

import (
	"github.com/df-mc/dragonfly/server/block/cube"
	"github.com/df-mc/dragonfly/server/item"
	"github.com/df-mc/dragonfly/server/player"
	"github.com/df-mc/dragonfly/server/world"
)

type spawnProtect struct {
	player.NopHandler
	spawn  cube.Pos
	radius int
}

func (h spawnProtect) HandleBlockBreak(ctx *player.Context, pos cube.Pos, _ *[]item.Stack, _ *int) {
	if h.inside(ctx, pos) {
		ctx.Cancel()
	}
}

func (h spawnProtect) HandleBlockPlace(ctx *player.Context, pos cube.Pos, _ world.Block) {
	if h.inside(ctx, pos) {
		ctx.Cancel()
	}
}

func (h spawnProtect) inside(ctx *player.Context, pos cube.Pos) bool {
	if h.radius <= 0 || ctx.Player().IsOp() {
		return false // off or an operator building
	}
	dx, dz := pos.X()-h.spawn.X(), pos.Z()-h.spawn.Z()
	return dx*dx+dz*dz <= h.radius*h.radius
}
