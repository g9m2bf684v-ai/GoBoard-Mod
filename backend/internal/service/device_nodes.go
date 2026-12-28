package service

import (
	"goboard/internal/node"
	"goboard/internal/store/db"
)

// deviceWarningServers 返回固定 8 条不可连接的设备超限提示节点。名称逐行按客户端
// 阅读顺序排列，避免一处名称里塞入全部说明而在 iPhone 上被截断。
func deviceWarningServers() []db.Server {
	names := []string{
		"⚠️ Device limit reached",
		"Personal plan – No sharing allowed",
		"Please sign in to the website → Device Management",
		"Kick an old device there, then reload this subscription",
		"⚠️ 已达设备数量上限",
		"个人套餐，禁止分享给他人",
		"请登录官网 →「设备管理」",
		"踢出旧设备后即可立即使用",
	}
	servers := make([]db.Server, 0, len(names))
	for i, name := range names {
		servers = append(servers, db.Server{
			ID: int64(999001 + i), Name: name, Protocol: node.Shadowsocks,
			Host: "127.0.0.1", Port: int32(44301 + i), RatePercent: 100,
			Visible: true, Enabled: true,
			Config: node.Config{Cipher: "aes-128-gcm", Obfs: node.ObfsPlain},
		})
	}
	return servers
}
