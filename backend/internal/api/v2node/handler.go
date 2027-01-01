// Package v2node registers the v2node-compatible node API. It is a separate
// surface from the soga node API so existing soga/GoBoardNode deployments keep
// working unchanged.
package v2node

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/vmihailenco/msgpack/v5"

	"goboard/internal/service"
	"goboard/internal/store/db"
	v2 "goboard/internal/v2node"
)

const (
	// maxNodeBody is the same order of magnitude as the source panel's node
	// upload limit. Large user counts still fit, but a node cannot allocate
	// unbounded memory.
	maxNodeBody = 64 << 20
	// maxNodeReportBody matches the soga node report limit. Push/alive/audit
	// reports contain bounded per-user rows, not the full user list.
	maxNodeReportBody = 16 << 20
	maxMachineBody    = 64 << 10
	// maxMetricsQuery bounds the URL-encoded host metrics sent on config pulls.
	// The real payload is a few hundred bytes; anything larger is ignored.
	maxMetricsQuery = 8 << 10
	// nodeReportConcurrency mirrors soga: at most two reports per node/route
	// are processed concurrently, with a short queue wait before 429.
	nodeReportConcurrency = 2
)

// nodeReportWait is a variable so tests can shorten the queue wait.
var nodeReportWait = 10 * time.Second

// Backend is the subset of the v2node service used by the HTTP contract. It is
// an interface so the protocol tests can exercise every header/payload rule
// without a database.
type Backend interface {
	AuthenticateNode(ctx context.Context, nodeID int64, nodeType, token, ip string) (*v2.NodeAuth, error)
	AuthenticateMachine(ctx context.Context, token string) (*v2.Machine, error)
	Enroll(ctx context.Context, code, hostname, version, ip string) (*v2.EnrollResult, error)
	Users(ctx context.Context, server *db.Server) ([]v2.User, error)
	Config(ctx context.Context, server *db.Server) (*v2.NodeConfig, error)
	Push(ctx context.Context, server *db.Server, data map[int64][2]int64) error
	Alive(ctx context.Context, server *db.Server, data map[int64][]string) error
	AliveList(ctx context.Context, server *db.Server) (map[int64]int, error)
	MachineConfig(ctx context.Context, machine *v2.Machine, ip, version, hostname string) (*v2.MachineConfig, error)
	ReportNodeErrors(ctx context.Context, machine *v2.Machine, list []v2.NodeError) error
	AuditRules(ctx context.Context, server *db.Server) ([]v2.AuditRule, error)
	ReportAudit(ctx context.Context, server *db.Server, records []v2.AuditRecord) error
	ReportMetrics(ctx context.Context, serverID int64, metrics *v2.Metrics) error
}

// Handler implements the v2node HTTP endpoints.
type settingsSource interface {
	Get() *service.Settings
}

type Handler struct {
	Backend Backend
	// Settings is optional for the protocol unit tests. Production wires the
	// live settings store so auth flags take effect without a restart.
	Settings settingsSource

	mu    sync.Mutex
	slots map[nodeReportKey]chan struct{}
}

type nodeReportKey struct {
	serverID int64
	route    string
}

func NewHandler(backend Backend, settings ...settingsSource) *Handler {
	h := &Handler{Backend: backend, slots: map[nodeReportKey]chan struct{}{}}
	if len(settings) > 0 {
		h.Settings = settings[0]
	}
	return h
}

// Register mounts the v2node API on the same HTTP server as the panel.
func (h *Handler) Register(r *gin.Engine) {
	r.Any("/api/v1/server/:class/:action", h.uniProxy)
	r.Any("/api/v2/server/config", h.nodeConfig)
	r.POST("/api/v2/server/machine/enroll", h.enroll)
	r.GET("/api/v2/server/machine/config", h.machineConfig)
	r.POST("/api/v2/server/machine/node-errors", h.nodeErrors)
}

func fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, v2.ErrUnauthorized):
		c.AbortWithStatus(http.StatusNotFound)
	case errors.Is(err, v2.ErrBadData), errors.Is(err, service.ErrInvalidReport):
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid data"})
	default:
		slog.ErrorContext(c.Request.Context(), "v2node 接口处理失败", "route", c.FullPath(), "err", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "internal error"})
	}
}

func limitBody(c *gin.Context, max int64) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, max)
}

// acquireReport bounds concurrent reports per node/action. The returned
// function must be called when the request finishes.
func (h *Handler) acquireReport(c *gin.Context, serverID int64, route string) (func(), bool) {
	key := nodeReportKey{serverID: serverID, route: route}
	h.mu.Lock()
	slot := h.slots[key]
	if slot == nil {
		slot = make(chan struct{}, nodeReportConcurrency)
		h.slots[key] = slot
	}
	h.mu.Unlock()
	timer := time.NewTimer(nodeReportWait)
	defer timer.Stop()
	select {
	case slot <- struct{}{}:
		return func() { <-slot }, true
	case <-timer.C:
		c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{"error": "too many requests"})
		return nil, false
	case <-c.Request.Context().Done():
		c.Abort()
		return nil, false
	}
}

func isBodyTooLarge(err error) bool {
	var maxErr *http.MaxBytesError
	return errors.As(err, &maxErr)
}

func reportBodyError(c *gin.Context, err error) {
	if isBodyTooLarge(err) {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "payload too large"})
		return
	}
	fail(c, err)
}

func queryNode(c *gin.Context) (int64, string) {
	id, _ := strconv.ParseInt(c.Query("node_id"), 10, 64)
	return id, c.Query("node_type")
}

// allowQueryToken returns whether ?token= is accepted. Tests without a live
// settings store retain the historical query-token behavior.
func (h *Handler) allowQueryToken() bool {
	if h.Settings == nil {
		return true
	}
	return h.Settings.Get().Server.AllowQueryToken
}

// nodeToken reads the node credential from query, X-Token or Authorization.
func nodeToken(c *gin.Context, allowQuery bool) string {
	if allowQuery {
		if v := strings.TrimSpace(c.Query("token")); v != "" {
			return v
		}
	}
	if v := strings.TrimSpace(c.GetHeader("X-Token")); v != "" {
		return v
	}
	v := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(v) > 7 && strings.EqualFold(v[:7], "Bearer ") {
		v = strings.TrimSpace(v[7:])
	}
	return v
}

// machineToken is the machine credential precedence used by the source
// panel: Authorization: Bearer first, then the token query parameter.
func (h *Handler) machineToken(c *gin.Context) string {
	v := strings.TrimSpace(c.GetHeader("Authorization"))
	if len(v) > 7 && strings.EqualFold(v[:7], "Bearer ") {
		return strings.TrimSpace(v[7:])
	}
	if !h.allowQueryToken() {
		return ""
	}
	return strings.TrimSpace(c.Query("token"))
}

func (h *Handler) authenticateNode(c *gin.Context) (*v2.NodeAuth, bool) {
	id, typ := queryNode(c)
	auth, err := h.Backend.AuthenticateNode(c.Request.Context(), id, typ, nodeToken(c, h.allowQueryToken()), c.ClientIP())
	if err != nil {
		fail(c, err)
		return nil, false
	}
	return auth, true
}

func (h *Handler) uniProxy(c *gin.Context) {
	if !strings.EqualFold(c.Param("class"), "UniProxy") {
		fail(c, v2.ErrUnauthorized)
		return
	}
	action := strings.ToLower(c.Param("action"))
	limit := int64(maxNodeBody)
	if action == "push" || action == "alive" || action == "audit" {
		limit = maxNodeReportBody
	}
	limitBody(c, limit)
	auth, ok := h.authenticateNode(c)
	if !ok {
		return
	}
	// MaxBytesReader only reports 413 after the limit is crossed. A malformed
	// oversized body can fail JSON parsing before that, so honour a declared
	// Content-Length first without buffering the request.
	if c.Request.ContentLength > limit {
		c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "payload too large"})
		return
	}
	ctx := c.Request.Context()
	server := auth.Server
	switch action {
	case "user":
		users, err := h.Backend.Users(ctx, server)
		if err != nil {
			fail(c, err)
			return
		}
		writeUsers(c, users)
	case "push":
		release, ok := h.acquireReport(c, server.ID, "push")
		if !ok {
			return
		}
		defer release()
		data, err := v2.ParseTrafficReader(c.Request.Body)
		if err != nil {
			reportBodyError(c, err)
			return
		}
		if err := h.Backend.Push(ctx, server, data); err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": true})
	case "alive":
		release, ok := h.acquireReport(c, server.ID, "alive")
		if !ok {
			return
		}
		defer release()
		data, err := v2.ParseAliveReader(c.Request.Body)
		if err != nil {
			reportBodyError(c, err)
			return
		}
		if err := h.Backend.Alive(ctx, server, data); err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": true})
	case "alivelist":
		list, err := h.Backend.AliveList(ctx, server)
		if err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"alive": list})
	case "config":
		config, err := h.Backend.Config(ctx, server)
		if err != nil {
			fail(c, err)
			return
		}
		writeTaggedJSON(c, config, true)
	case "audit":
		if c.Request.Method == http.MethodGet {
			rules, err := h.Backend.AuditRules(ctx, server)
			if err != nil {
				fail(c, err)
				return
			}
			writeTaggedJSON(c, gin.H{"rules": rules}, true)
			return
		}
		if c.Request.Method != http.MethodPost {
			fail(c, v2.ErrUnauthorized)
			return
		}
		release, ok := h.acquireReport(c, server.ID, "audit")
		if !ok {
			return
		}
		defer release()
		var in struct {
			Records []v2.AuditRecord `json:"records"`
		}
		dec := json.NewDecoder(c.Request.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&in); err != nil {
			if isBodyTooLarge(err) {
				c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "payload too large"})
				return
			}
			fail(c, v2.ErrBadData)
			return
		}
		if err := h.Backend.ReportAudit(ctx, server, in.Records); err != nil {
			fail(c, err)
			return
		}
		c.JSON(http.StatusOK, gin.H{"data": true})
	default:
		fail(c, v2.ErrUnauthorized)
	}
}

func (h *Handler) nodeConfig(c *gin.Context) {
	limitBody(c, maxMachineBody)
	auth, ok := h.authenticateNode(c)
	if !ok {
		return
	}
	config, err := h.Backend.Config(c.Request.Context(), auth.Server)
	if err != nil {
		fail(c, err)
		return
	}
	if metrics := metricsQuery(c); metrics != nil {
		// Telemetry must never break a node config pull.
		_ = h.Backend.ReportMetrics(c.Request.Context(), auth.Server.ID, metrics)
	}
	writeTaggedJSON(c, config, true)
}

// metricsQuery decodes the optional metrics query parameter. The v2node core
// sends a JSON object with host CPU/memory/disk/uptime information. Malformed
// or oversized values are ignored, and the raw value is never logged because
// it may contain host addresses.
func metricsQuery(c *gin.Context) *v2.Metrics {
	raw := c.Query("metrics")
	if len(raw) == 0 || len(raw) > maxMetricsQuery {
		return nil
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var metrics v2.Metrics
	if err := json.Unmarshal([]byte(raw), &metrics); err != nil {
		return nil
	}
	return &metrics
}

func (h *Handler) enroll(c *gin.Context) {
	limitBody(c, maxMachineBody)
	var in struct {
		Code     string `json:"code"`
		Hostname string `json:"hostname"`
		Version  string `json:"version"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&in); err != nil {
		fail(c, v2.ErrUnauthorized)
		return
	}
	out, err := h.Backend.Enroll(c.Request.Context(), in.Code, in.Hostname, in.Version, c.ClientIP())
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *Handler) machineConfig(c *gin.Context) {
	machine, err := h.Backend.AuthenticateMachine(c.Request.Context(), h.machineToken(c))
	if err != nil {
		fail(c, err)
		return
	}
	cfg, err := h.Backend.MachineConfig(c.Request.Context(), machine, c.ClientIP(), c.Query("version"), c.Query("hostname"))
	if err != nil {
		fail(c, err)
		return
	}
	if metrics := metricsQuery(c); metrics != nil {
		// The machine heartbeat describes its host, which is shared by all nodes
		// assigned to that machine.
		for _, node := range cfg.Nodes {
			_ = h.Backend.ReportMetrics(c.Request.Context(), node.NodeID, metrics)
		}
	}
	writeTaggedJSON(c, cfg, false)
}

func (h *Handler) nodeErrors(c *gin.Context) {
	limitBody(c, maxMachineBody)
	machine, err := h.Backend.AuthenticateMachine(c.Request.Context(), h.machineToken(c))
	if err != nil {
		fail(c, err)
		return
	}
	var in struct {
		Errors []v2.NodeError `json:"errors"`
	}
	if err := json.NewDecoder(c.Request.Body).Decode(&in); err != nil {
		fail(c, v2.ErrBadData)
		return
	}
	if err := h.Backend.ReportNodeErrors(c.Request.Context(), machine, in.Errors); err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func writeUsers(c *gin.Context, users []v2.User) {
	body := v2.UsersEnvelope{Users: users}
	if users == nil {
		body.Users = []v2.User{}
	}
	if strings.Contains(strings.ToLower(c.GetHeader("X-Response-Format")), "msgpack") {
		encoded, err := msgpack.Marshal(body)
		if err != nil {
			fail(c, err)
			return
		}
		tag := strongETag(encoded)
		c.Header("ETag", tag)
		if matchETag(c.GetHeader("If-None-Match"), tag) {
			c.Status(http.StatusNotModified)
			return
		}
		c.Data(http.StatusOK, "application/x-msgpack", encoded)
		return
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		fail(c, err)
		return
	}
	tag := strongETag(encoded)
	c.Header("ETag", tag)
	if matchETag(c.GetHeader("If-None-Match"), tag) {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "application/json", encoded)
}

func writeTaggedJSON(c *gin.Context, value any, weak bool) {
	encoded, err := json.Marshal(value)
	if err != nil {
		fail(c, err)
		return
	}
	tag := strongETag(encoded)
	c.Header("ETag", tag)
	if matchETag(c.GetHeader("If-None-Match"), tag) {
		c.Status(http.StatusNotModified)
		return
	}
	c.Data(http.StatusOK, "application/json", encoded)
}

// strongETag returns a quoted SHA-256 prefix, matching GoBoard's node ETags.
func strongETag(body []byte) string {
	sum := sha256.Sum256(body)
	return `"` + hex.EncodeToString(sum[:16]) + `"`
}

// matchETag compares an If-None-Match header with an ETag. Weak validators,
// lists and whitespace are accepted; this is intentionally more forgiving
// than exact equality so reverse proxies which add W/ do not defeat 304.
func matchETag(header, tag string) bool {
	if header == "" {
		return false
	}
	for candidate := range strings.SplitSeq(header, ",") {
		candidate = strings.TrimSpace(candidate)
		candidate = strings.TrimPrefix(candidate, "W/")
		candidate = strings.Trim(candidate, `"`)
		if candidate != "" && candidate == strings.Trim(tag, `"`) {
			return true
		}
	}
	return false
}
