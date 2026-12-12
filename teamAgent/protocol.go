// Package teamAgent 为后续被控端提供协议入口，避免业务层各自维护版本规则。
package teamAgent

import "auto-bgi/teamProto"

// ProtocolVersion 直接复用共享版本，保证客户端与被控端遵循同一套协议。
const ProtocolVersion = teamProto.ProtocolVersion

// ValidateProtocolVersion 在连接建立前统一拒绝不兼容的版本，避免后续载荷被误读。
func ValidateProtocolVersion(version int) error {
	return teamProto.ValidateVersion(version)
}
