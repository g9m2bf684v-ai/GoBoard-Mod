package legacy

import (
	"net/http"
	"net/url"

	"github.com/gin-gonic/gin"

	"goboard/internal/api/session"
	"goboard/internal/auth"
	"goboard/internal/service"
)

// authData 构造 v2board /auth/login 与 /auth/register 的 data 字段。
// auth_data 是 GoBoard 用户端 JWT，旧客户端只需把它原样保存并作为
// auth_data/Authorization 回传；兼容层随后按原生会话表校验。
func (h *Handler) authData(c *gin.Context, token string) (gin.H, error) {
	claims, err := h.Accounts.Claims(auth.AudienceUser, token)
	if err != nil {
		return nil, err
	}
	user, err := h.Store.UserByID(c.Request.Context(), claims.AccountID)
	if err != nil {
		return nil, err
	}
	admin := 0
	if user.IsAdmin {
		admin = 1
	}
	return gin.H{"token": user.SubscribeToken, "is_admin": admin, "auth_data": token}, nil
}

func (h *Handler) respondAuth(c *gin.Context, sess *service.Session, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	data, err := h.authData(c, sess.Token)
	if err != nil {
		fail(c, err)
		return
	}
	ok(c, data)
}

func (h *Handler) login(c *gin.Context) {
	in := input(c)
	email, password := text(in, "email"), text(in, "password")
	if email == "" {
		malformed(c, "email", "邮箱不能为空")
		return
	}
	if password == "" {
		malformed(c, "password", "密码不能为空")
		return
	}
	sess, err := h.Accounts.Login(c.Request.Context(), auth.AudienceUser, email, password, session.ClientOf(c))
	h.respondAuth(c, sess, err)
}

func (h *Handler) register(c *gin.Context) {
	in := input(c)
	email, password := text(in, "email"), text(in, "password")
	if email == "" {
		malformed(c, "email", "邮箱不能为空")
		return
	}
	if password == "" {
		malformed(c, "password", "密码不能为空")
		return
	}
	sess, err := h.Accounts.Register(c.Request.Context(), service.RegisterInput{
		Email: email, Password: password,
		EmailCode: text(in, "email_code"), InviteCode: text(in, "invite_code"),
		CaptchaToken: text(in, "recaptcha_data"),
	}, session.ClientOf(c))
	h.respondAuth(c, sess, err)
}

func (h *Handler) forget(c *gin.Context) {
	in := input(c)
	email, code, password := text(in, "email"), text(in, "email_code"), text(in, "password")
	if email == "" {
		malformed(c, "email", "邮箱不能为空")
		return
	}
	if code == "" {
		malformed(c, "email_code", "邮箱验证码不能为空")
		return
	}
	if password == "" {
		malformed(c, "password", "密码不能为空")
		return
	}
	if err := h.Accounts.ResetPassword(c.Request.Context(), service.ResetPasswordInput{
		Email: email, EmailCode: code, Password: password,
	}, session.ClientOf(c)); err != nil {
		fail(c, err)
		return
	}
	ok(c, true)
}

func (h *Handler) sendEmailVerify(c *gin.Context) {
	in := input(c)
	email := text(in, "email")
	if email == "" {
		malformed(c, "email", "邮箱不能为空")
		return
	}
	purpose := service.CodeRegister
	if text(in, "isforget") == "1" {
		purpose = service.CodeResetPassword
	}
	if err := h.Accounts.SendCode(c.Request.Context(), purpose, email, text(in, "recaptcha_data"), session.ClientOf(c)); err != nil {
		fail(c, err)
		return
	}
	ok(c, true)
}

func (h *Handler) pv(c *gin.Context) {
	if h.Invites != nil {
		if err := h.Invites.Visit(c.Request.Context(), text(input(c), "invite_code"), c.ClientIP()); err != nil {
			fail(c, err)
			return
		}
	}
	ok(c, true)
}

// token2Login 兼容旧前端的 two-step 登录：verify 是 GoBoard 的一次性登录令牌，
// token 参数则保持原项目的跳转行为，供用户端页面继续处理。
func (h *Handler) token2Login(c *gin.Context) {
	in := input(c)
	if verify := text(in, "verify"); verify != "" {
		sess, err := h.Accounts.LoginWithToken(c.Request.Context(), verify, session.ClientOf(c))
		h.respondAuth(c, sess, err)
		return
	}
	if token := text(in, "token"); token != "" {
		redirect := text(in, "redirect")
		if redirect == "" {
			redirect = "dashboard"
		}
		base := h.Settings.Get().Site.SiteURL
		if base == "" {
			base = "http://" + c.Request.Host
		}
		c.Redirect(http.StatusFound, base+"/#/login?verify="+url.QueryEscape(token)+"&redirect="+url.QueryEscape(redirect))
		return
	}
	c.Status(http.StatusOK)
}
