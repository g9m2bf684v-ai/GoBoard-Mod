package legacy

import (
	"github.com/gin-gonic/gin"
)

// guestConfig 对应原项目 guest/comm/config。未开启邮箱后缀白名单时返回 0，
// 与原接口保持一致（前端据此决定是否展示白名单说明）。
func (h *Handler) guestConfig(c *gin.Context) {
	s := h.Settings.Get()
	var suffix any = 0
	if s.Safe.EmailSuffixWhitelistEnabled {
		suffix = s.Safe.EmailSuffixWhitelist
	}
	captcha := 0
	if s.Safe.CaptchaEnabled {
		captcha = 1
	}
	siteKey := s.Safe.RecaptchaSiteKey
	if s.Safe.CaptchaType == "recaptcha_v3" {
		siteKey = s.Safe.RecaptchaV3SiteKey
	} else if s.Safe.CaptchaType == "turnstile" {
		siteKey = s.Safe.TurnstileSiteKey
	}
	invite := 0
	if s.Invite.InviteRequired {
		invite = 1
	}
	emailVerify := 0
	if s.Safe.EmailVerificationEnabled {
		emailVerify = 1
	}
	ok(c, gin.H{
		"tos_url":                  nullableString(s.Site.TosURL),
		"is_email_verify":          emailVerify,
		"is_invite_force":          invite,
		"email_whitelist_suffix":   suffix,
		"is_recaptcha":             captcha,
		"recaptcha_site_key":       nullableString(siteKey),
		"app_description":          nullableString(s.Site.Description),
		"app_url":                  nullableString(s.Site.SiteURL),
		"logo":                     nullableString(s.Site.LogoURL),
		"allow_copy_subscribe_url": 1,
	})
}

// userConfig 对应原项目 user/comm/config。
func (h *Handler) userConfig(c *gin.Context) {
	s := h.Settings.Get()
	isTelegram, withdrawClose := 0, 0
	if s.Telegram.BotEnabled {
		isTelegram = 1
	}
	if !s.Invite.WithdrawEnabled {
		withdrawClose = 1
	}
	ok(c, gin.H{
		"is_telegram":                    isTelegram,
		"telegram_discuss_link":          nullableString(s.Telegram.DiscussLink),
		"stripe_pk":                      nil,
		"withdraw_methods":               s.Invite.WithdrawMethods,
		"withdraw_close":                 withdrawClose,
		"currency":                       s.Site.Currency,
		"currency_symbol":                s.Site.CurrencySymbol,
		"commission_distribution_enable": boolInt(s.Invite.DistributionEnabled),
		"commission_distribution_l1":     s.Invite.DistributionRateL1,
		"commission_distribution_l2":     s.Invite.DistributionRateL2,
		"commission_distribution_l3":     s.Invite.DistributionRateL3,
	})
}

func nullableString(v string) any {
	if v == "" {
		return nil
	}
	return v
}

func boolInt(v bool) int {
	if v {
		return 1
	}
	return 0
}

func (h *Handler) telegramBotInfo(c *gin.Context) {
	username := ""
	if h.TelegramBot != nil {
		username = h.TelegramBot.Username()
	}
	ok(c, gin.H{"username": username})
}
