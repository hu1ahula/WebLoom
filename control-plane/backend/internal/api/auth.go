package api

import (
	"context"
	"crypto/rand"
	"net/http"
	"regexp"
	"sync"
	"time"

	platform "crawler/control-plane/internal"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const sessionCookie = "webloom_session"

var passwordDigest = regexp.MustCompile(`^[0-9a-f]{64}$`)

type loginSession struct {
	ctx     context.Context
	cancel  context.CancelFunc
	expires time.Time
}

type authServer struct {
	cfg      platform.Auth
	mu       sync.Mutex
	sessions map[string]*loginSession
	// Bound bcrypt work and consecutive failures globally for the single account.
	loginMu      sync.Mutex
	failures     int
	blockedUntil time.Time
}

func registerAuth(g *gin.RouterGroup, cfg platform.Auth) {
	a := &authServer{cfg: cfg, sessions: make(map[string]*loginSession)}
	g.GET("/auth/session", func(c *gin.Context) { a.status(c, a.lookup(c)) })
	g.POST("/auth/login", a.login)
	g.POST("/auth/logout", func(c *gin.Context) {
		if s := a.lookup(c); s != nil {
			s.cancel()
		}
		cookie(c, "", -1)
		c.Status(http.StatusNoContent)
	})
	// All business endpoints are registered after this gate, including files and SSE.
	if cfg.IsEnabled() {
		g.Use(a.require)
	}
}

func cookie(c *gin.Context, value string, age int) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: sessionCookie, Value: value, Path: "/api", MaxAge: age,
		HttpOnly: true, SameSite: http.SameSiteStrictMode,
		Secure: c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https",
	})
}

func (a *authServer) lookup(c *gin.Context) *loginSession {
	key, err := c.Request.Cookie(sessionCookie)
	if err != nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	s := a.sessions[key.Value]
	if s == nil || s.ctx.Err() != nil || !time.Now().Before(s.expires) {
		return nil
	}
	return s
}

func (a *authServer) require(c *gin.Context) {
	s := a.lookup(c)
	if s == nil {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请登录或重新登录", "code": "login_required"})
		return
	}
	// Logout and expiry must also stop active event streams and exports.
	ctx, cancel := context.WithCancel(c.Request.Context())
	defer cancel()
	stop := context.AfterFunc(s.ctx, cancel)
	defer stop()
	c.Request = c.Request.WithContext(ctx)
	c.Next()
}

func (a *authServer) status(c *gin.Context, s *loginSession) {
	out := gin.H{"enabled": a.cfg.IsEnabled(), "authenticated": s != nil}
	if s != nil {
		out["username"] = a.cfg.Username
		out["expiresInMs"] = time.Until(s.expires).Milliseconds()
	}
	c.JSON(http.StatusOK, out)
}

func (a *authServer) login(c *gin.Context) {
	if !a.cfg.IsEnabled() {
		c.JSON(http.StatusForbidden, gin.H{"error": "认证已关闭"})
		return
	}
	var input struct {
		Username       string `json:"username"`
		PasswordSHA256 string `json:"passwordSha256"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	if c.ContentType() != "application/json" {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "请使用 JSON 提交登录信息"})
		return
	}
	if !body(c, &input) {
		return
	}
	if !a.loginMu.TryLock() {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "正在验证登录，请稍后再试"})
		return
	}
	defer a.loginMu.Unlock()
	if time.Now().Before(a.blockedUntil) {
		c.JSON(http.StatusTooManyRequests, gin.H{"error": "登录失败次数过多，请稍后再试"})
		return
	}
	if !passwordDigest.MatchString(input.PasswordSHA256) ||
		bcrypt.CompareHashAndPassword([]byte(a.cfg.PasswordHash), []byte(input.PasswordSHA256)) != nil ||
		input.Username != a.cfg.Username {
		a.failures++
		if a.failures >= 5 {
			a.blockedUntil = time.Now().Add(time.Minute)
			a.failures = 0
		}
		c.JSON(http.StatusUnauthorized, gin.H{"error": "用户名或密码错误"})
		return
	}
	a.failures = 0
	if old := a.lookup(c); old != nil {
		old.cancel()
	}
	key := rand.Text()
	expires := time.Now().Add(a.cfg.SessionTTL)
	ctx, cancel := context.WithDeadline(context.Background(), expires)
	s := &loginSession{ctx, cancel, expires}
	a.mu.Lock()
	if len(a.sessions) >= 32 {
		var oldest string
		for k, item := range a.sessions {
			if oldest == "" || item.expires.Before(a.sessions[oldest].expires) {
				oldest = k
			}
		}
		a.sessions[oldest].cancel()
		delete(a.sessions, oldest)
	}
	a.sessions[key] = s
	a.mu.Unlock()
	context.AfterFunc(ctx, func() {
		a.mu.Lock()
		delete(a.sessions, key)
		a.mu.Unlock()
	})
	cookie(c, key, int(a.cfg.SessionTTL/time.Second))
	a.status(c, s)
}
