/*
 _____               _____
|_   _| __ _   _  __|_   _|__ _ __ ___  _ __ ___
  | || '__| | | | |/ _ \| |/ _ \ '_ ` _ \| '_ ` _ \
  | || |  | |_| |  __/| |  __/ | | | | | | | | | |
  |_||_|  \__,_|\___||_|\___|_| |_| |_|_| |_| |_|_|

 _____ __  __       ____                               __ _
|_   _|  \/  |     | | | '__/ _` |/ _` |/ _ \| '_ \| |_| | | | |
  | | | |\/| |_____| | | | '__/ _` |/ _` |/ _ \| '_ \| |_| | | | |
  | | | |  | |_____| |_| | | | (_| | (_| | (_) | | | |  _| | |_| |
  |_| |_|  |_|     |____/|_|  \__,_|\__, |\___/|_| |_| |_| |_|\__, |
                                    |___/                   |___/

@author TrueTemm
@link   https://github.com/TrueTemm
TM-Dragonfly Project
*/

package session

import (
	"strings"

	"github.com/df-mc/dragonfly/server/world"
	"github.com/sandertv/gophertunnel/minecraft/protocol/packet"
)

type TextHandler struct{}

func (TextHandler) Handle(p packet.Packet, s *Session, _ *world.Tx, c Controllable) error {
	pk := p.(*packet.Text)
	s.conf.Log.Debug("Text inbound", "type", pk.TextType, "source", pk.SourceName, "xuid", pk.XUID, "platform", pk.PlatformChatID, "msg", pk.Message, "params", pk.Parameters)

	// 网易客户端的字段布局与标准略有差异，SourceName/XUID 不做强校验；
	// 只要有消息内容就广播，避免字段不一致被丢包或断连。
	if pk.TextType != packet.TextTypeChat {
		return nil
	}
	if strings.TrimSpace(pk.Message) == "" {
		return nil
	}
	c.Chat(pk.Message)
	return nil
}
