package pdu

import (
	"errors"
	"fmt"
)

const (
	ERRINFO_RPC_INITIATED_LOGOFF             uint32 = 0x00000002
	ERRINFO_DISCONNECTED_BY_OTHER_CONNECTION uint32 = 0x00000005
	ERRINFO_LOGOFF_BY_USER                   uint32 = 0x0000000C
)

// ErrorInfoError 保留服务端 SET_ERROR_INFO_PDU 携带的原始错误码。
type ErrorInfoError struct {
	Code uint32
}

func (e *ErrorInfoError) Error() string {
	return fmt.Sprintf("RDP SET_ERROR_INFO_PDU: errorInfo=0x%08X", e.Code)
}

// IsSessionLogoff 判断服务端是否因为会话注销而断开连接。
func IsSessionLogoff(err error) bool {
	var infoErr *ErrorInfoError
	if !errors.As(err, &infoErr) || infoErr == nil {
		return false
	}
	return infoErr.Code == ERRINFO_RPC_INITIATED_LOGOFF || infoErr.Code == ERRINFO_LOGOFF_BY_USER
}
