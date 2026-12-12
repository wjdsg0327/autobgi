package Mihoyo

import (
	"auto-bgi/genshin/mysaccount"
	"encoding/base64"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/skip2/go-qrcode"
)

// ReadCK 停用旧凭据读取协议，任何客户端均不得获取已保存 CK。
func ReadCK(c *gin.Context) {
	c.JSON(http.StatusGone, gin.H{"status": "error", "message": "凭据仅供 ABGI 后端调用，请在米游社账户管理操作"})
}

func Qrcode(c *gin.Context) {
	appID := 0

	ticket, qrUrl, device, err := FetchQRCode(appID)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}

	// 生成二维码图片字节流
	var png []byte
	png, _ = qrcode.Encode(qrUrl, qrcode.Medium, 256)

	// 这里返回 ticket 和 device 供前端下一步查询，同时直接显示二维码
	// 实际开发中可以将二维码转为 Base64 返回
	qrBase64 := base64.StdEncoding.EncodeToString(png)

	c.JSON(200, gin.H{
		"ticket":   ticket,
		"device":   device,
		"app_id":   appID,
		"qr_image": "data:image/png;base64," + qrBase64,
		"tips":     "请在获取后调用 /api/check 接口开始轮询",
	})
}

func Check(c *gin.Context) {
	ticket := c.Query("ticket")
	device := c.Query("device")
	appID := 0

	if ticket == "" || device == "" {
		c.JSON(400, gin.H{"error": "参数不足"})
		return
	}

	// 所有网页扫码均使用临时流程，不覆盖旧文件，也不回传原始凭据。
	status, result, err := QueryQRStatusTemporary(appID, ticket, device)
	if err != nil {
		// 确认授权后二维码可能已被消费，把兑换失败的原因作为终态返回。
		logMysErrorf("米哈游扫码登录处理失败: status=%s error=%v", status, err)
		c.JSON(http.StatusBadGateway, gin.H{"status": qrStatusFailed, "error": err.Error(), "retryable": status == ""})
		return
	}

	payload := gin.H{"status": status}
	if status == qrStatusSuccess {
		loginTicket, err := mysaccount.IssueLoginTicket(result)
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "failed", "message": err.Error()})
			return
		}
		payload["loginTicket"] = loginTicket
		payload["message"] = "扫码成功，请在十分钟内保存账户"
	} else if status == qrStatusExpired {
		payload["message"] = "二维码已过期"
	} else if status == qrStatusCancelled {
		// 用户在手机上取消时单独提示，允许直接生成新的二维码。
		payload["message"] = "已在手机上取消扫码登录"
	}
	c.JSON(http.StatusOK, payload)
}
