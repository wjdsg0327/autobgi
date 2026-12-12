package mysaccount

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"
	"time"
)

// 登录结果仅短期留在服务端内存，浏览器得到不可逆随机票据。
var loginTickets = struct {
	sync.Mutex
	values map[string]loginTicket
}{values: make(map[string]loginTicket)}

type loginTicket struct {
	result  string
	expires time.Time
}

// IssueLoginTicket 限制数量与有效期，防止未保存扫码结果无限占用内存。
func IssueLoginTicket(result string) (string, error) {
	loginTickets.Lock()
	defer loginTickets.Unlock()
	for token, value := range loginTickets.values {
		if !time.Now().Before(value.expires) {
			delete(loginTickets.values, token)
		}
	}
	if len(loginTickets.values) >= 128 {
		return "", errors.New("待保存登录过多，请稍后重新扫码")
	}
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(raw[:])
	loginTickets.values[token] = loginTicket{result: result, expires: time.Now().Add(10 * time.Minute)}
	return token, nil
}

// WithLoginTicket 保存成功后立即作废，失败可在有效期内重试；锁防止重复兑换。
func WithLoginTicket(token string, save func(string) error) error {
	loginTickets.Lock()
	defer loginTickets.Unlock()
	value, ok := loginTickets.values[token]
	if !ok || !time.Now().Before(value.expires) {
		delete(loginTickets.values, token)
		return errors.New("登录票据已失效，请重新扫码")
	}
	if err := save(value.result); err != nil {
		return err
	}
	delete(loginTickets.values, token)
	return nil
}
