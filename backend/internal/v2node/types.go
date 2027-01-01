// Package v2node implements the v2node-compatible node API and machine
// enrollment used by the gvboard v2node build. The panel keeps its existing
// soga node API; this package adds the second node protocol without changing
// the subscription or user model.
package v2node

import (
	"encoding/json"
	"time"

	"goboard/internal/store/db"
)

// TokenPrefix is the prefix of machine credentials. Machine credentials are
// always 32 random bytes in hex after this prefix.
const TokenPrefix = "gvm_"

// User is one row of the UniProxy/user response. v2node identifies users by
// ID and expects UUID for every protocol; password and username are extra
// fields used by protocols that need them.
type User struct {
	ID            int64  `json:"id" msgpack:"id"`
	UUID          string `json:"uuid" msgpack:"uuid"`
	SpeedLimit    int64  `json:"speed_limit" msgpack:"speed_limit"`
	DeviceLimit   int64  `json:"device_limit" msgpack:"device_limit"`
	NodeConnector int64  `json:"node_connector,omitempty" msgpack:"node_connector,omitempty"`
	Username      string `json:"username,omitempty" msgpack:"username,omitempty"`
	Password      string `json:"password,omitempty" msgpack:"password,omitempty"`
}

// UsersEnvelope is the JSON/msgpack body of GET /UniProxy/user.
type UsersEnvelope struct {
	Users []User `json:"users" msgpack:"users"`
}

// NodeError is reported by a machine when one of its nodes could not start.
type NodeError struct {
	NodeID int64  `json:"node_id"`
	Error  string `json:"error"`
}

// Machine is a v2node machine (a host running one or more nodes).
type Machine struct {
	ID              int64       `json:"id"`
	Name            string      `json:"name"`
	TokenHash       *string     `json:"-"`
	EnrollHash      *string     `json:"-"`
	EnrollExpiresAt *time.Time  `json:"enroll_expires_at,omitempty"`
	EnrolledAt      *time.Time  `json:"enrolled_at,omitempty"`
	Hostname        string      `json:"hostname"`
	Version         string      `json:"version"`
	IP              string      `json:"ip"`
	LastSeenAt      *time.Time  `json:"last_seen_at,omitempty"`
	LogLevel        string      `json:"log_level"`
	UpdateVersion   string      `json:"update_version,omitempty"`
	UpdateID        int64       `json:"update_id,omitempty"`
	UpdateError     string      `json:"update_error,omitempty"`
	NodeErrors      []NodeError `json:"node_errors"`
	Sort            int32       `json:"sort"`
	Remark          string      `json:"remark"`
	CreatedAt       time.Time   `json:"created_at"`
	UpdatedAt       time.Time   `json:"updated_at"`
	// Enrolled and Online are computed for admin responses.
	Enrolled  bool    `json:"enrolled"`
	Online    bool    `json:"online"`
	ServerIDs []int64 `json:"server_ids"`
}

// MachineInput is the admin create/update payload. NodeIDs are target server
// IDs; each must have been enabled for v2node first.
type MachineInput struct {
	Name      string  `json:"name"`
	ServerIDs []int64 `json:"server_ids"`
	LogLevel  string  `json:"log_level"`
	Remark    string  `json:"remark"`
}

// CreatedMachine contains the plaintext enrollment code. It is only returned
// by create and re-enroll; the database stores its SHA-256 hash.
type CreatedMachine struct {
	Machine   *Machine `json:"machine"`
	Code      string   `json:"code"`
	ExpiresAt int64    `json:"expires_at"`
}

// EnrollResult is returned by /api/v2/server/machine/enroll.
type EnrollResult struct {
	MachineID int64  `json:"machine_id"`
	Token     string `json:"token"`
}

// MachineNode is one node in /api/v2/server/machine/config.
type MachineNode struct {
	NodeID      int64  `json:"node_id"`
	Name        string `json:"name"`
	AuditEnable bool   `json:"audit_enable"`
}

// MachineUpdate tells a machine to upgrade v2node. It is reserved for the
// later automatic update feature.
type MachineUpdate struct {
	Version string `json:"version"`
	ID      int64  `json:"id"`
}

// MachineConfig is returned by /api/v2/server/machine/config.
type MachineConfig struct {
	LogLevel     string         `json:"log_level"`
	PullInterval int32          `json:"pull_interval"`
	Nodes        []MachineNode  `json:"nodes"`
	Update       *MachineUpdate `json:"update,omitempty"`
}

// NodeAuth is a successfully authenticated v2node node request. The actor is
// either a node token or a machine token restricted to that node.
type NodeAuth struct {
	Server    *db.Server
	MachineID *int64
}

// NodeSettings are the v2node-only settings stored per target server. They
// are intentionally separate from the soga settings so existing soga nodes
// and subscriptions stay byte-for-byte compatible.
type NodeSettings struct {
	ServerID             int64    `json:"-"`
	MachineID            *int64   `json:"machine_id,omitempty"`
	ListenIP             string   `json:"listen_ip"`
	TrustedXForwardedFor []string `json:"trusted_x_forwarded_for"`
	CertMode             string   `json:"cert_mode"`
	CertFile             string   `json:"cert_file"`
	KeyFile              string   `json:"key_file"`
	Provider             string   `json:"provider"`
	DNSEnv               string   `json:"dns_env"`
	TLSCert              string   `json:"tls_cert,omitempty"`
	TLSKey               string   `json:"tls_key,omitempty"`
	RejectUnknownSNI     bool     `json:"reject_unknown_sni"`
	MTU                  uint16   `json:"mtu"`
	ServerPortRange      string   `json:"server_port_range"`
	UserHintIsMandatory  bool     `json:"user_hint_is_mandatory"`
	AuditEnable          bool     `json:"audit_enable"`
	SS2022Mode           string   `json:"ss2022_mode"`
	// OxriftRouting is the v2node 1.4.0 native routing policy (Oxrift v0.0.7).
	// It is already validated and compacted by normalizeNodeSettings.
	OxriftRouting   json.RawMessage `json:"oxrift_routing,omitempty"`
	OxriftMultiplex json.RawMessage `json:"oxrift_multiplex,omitempty"`
	OxriftTuic      json.RawMessage `json:"oxrift_tuic,omitempty"`
	Sort            int32           `json:"sort"`
	CreatedAt       time.Time       `json:"created_at,omitempty"`
	UpdatedAt       time.Time       `json:"updated_at,omitempty"`
}

// NodeSummary is a compact list row for selecting v2node-enabled servers.
type NodeSummary struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Protocol  string `json:"protocol"`
	MachineID *int64 `json:"machine_id,omitempty"`
	Enabled   bool   `json:"enabled"`
	Sort      int32  `json:"sort"`
}

// NodeSettingsInput is the admin payload for enabling or changing a v2node node.
type NodeSettingsInput struct {
	ListenIP             string   `json:"listen_ip"`
	TrustedXForwardedFor []string `json:"trusted_x_forwarded_for"`
	CertMode             string   `json:"cert_mode"`
	CertFile             string   `json:"cert_file"`
	KeyFile              string   `json:"key_file"`
	Provider             string   `json:"provider"`
	DNSEnv               string   `json:"dns_env"`
	TLSCert              string   `json:"tls_cert"`
	TLSKey               string   `json:"tls_key"`
	RejectUnknownSNI     bool     `json:"reject_unknown_sni"`
	MTU                  uint16   `json:"mtu"`
	ServerPortRange      string   `json:"server_port_range"`
	UserHintIsMandatory  bool     `json:"user_hint_is_mandatory"`
	AuditEnable          bool     `json:"audit_enable"`
	SS2022Mode           string   `json:"ss2022_mode"`
	// The three Oxrift documents are sent as JSON objects, never as strings
	// containing JSON. Empty or null values are stored as NULL.
	OxriftRouting   json.RawMessage `json:"oxrift_routing,omitempty"`
	OxriftMultiplex json.RawMessage `json:"oxrift_multiplex,omitempty"`
	OxriftTuic      json.RawMessage `json:"oxrift_tuic,omitempty"`
}

// NodeSettingsView is returned by the admin v2node-node endpoints.
type NodeSettingsView struct {
	Enabled  bool   `json:"enabled"`
	NodeID   int64  `json:"node_id"`
	Protocol string `json:"protocol"`
	Name     string `json:"name"`
	// NodeToken is the HMAC token used by a node-token (non-machine) v2node.
	NodeToken string `json:"node_token,omitempty"`
	NodeSettings
}

// NodeConfig is the response of /api/v2/server/config. Fields mirror the
// gvboard v2node config contract. Optional fields are omitted.
type NodeConfig struct {
	Protocol              string      `json:"protocol"`
	ListenIP              string      `json:"listen_ip,omitempty"`
	ServerPort            int         `json:"server_port"`
	TLS                   int         `json:"tls"`
	TLSSettings           TLSSettings `json:"tls_settings"`
	Network               string      `json:"network,omitempty"`
	NetworkSettings       any         `json:"network_settings,omitempty"`
	TrustedXForwardedFor  []string    `json:"trusted_x_forwarded_for,omitempty"`
	Encryption            string      `json:"encryption,omitempty"`
	EncryptionSettings    any         `json:"encryption_settings,omitempty"`
	Flow                  string      `json:"flow,omitempty"`
	Cipher                string      `json:"cipher,omitempty"`
	ServerKey             string      `json:"server_key,omitempty"`
	CongestionControl     string      `json:"congestion_control,omitempty"`
	ZeroRTTHandshake      bool        `json:"zero_rtt_handshake,omitempty"`
	PaddingScheme         []string    `json:"padding_scheme,omitempty"`
	UpMbps                int64       `json:"up_mbps,omitempty"`
	DownMbps              int64       `json:"down_mbps,omitempty"`
	Obfs                  string      `json:"obfs,omitempty"`
	ObfsPassword          string      `json:"obfs_password,omitempty"`
	IgnoreClientBandwidth bool        `json:"ignore_client_bandwidth,omitempty"`
	// Mieru-only fields.
	PortBindings        []PortBinding `json:"port_bindings,omitempty"`
	MTU                 int           `json:"mtu,omitempty"`
	TrafficPattern      string        `json:"traffic_pattern,omitempty"`
	UserHintIsMandatory bool          `json:"user_hint_is_mandatory,omitempty"`
	// BaseConfig and Routes are common to all v2node protocols.
	BaseConfig BaseConfig `json:"base_config"`
	Routes     []any      `json:"routes,omitempty"`
	// Oxrift v0.0.7 native policy fields (v2node 1.4.0). Nil/empty values are
	// omitted so older nodes and nodes without policies keep the exact old
	// config and ETag.
	OxriftRouting   json.RawMessage `json:"oxrift_routing,omitempty"`
	OxriftMultiplex json.RawMessage `json:"oxrift_multiplex,omitempty"`
	OxriftTuic      json.RawMessage `json:"oxrift_tuic,omitempty"`
}

// TLSSettings mirrors v2node's tls_settings object.
type TLSSettings struct {
	ServerName       string   `json:"server_name,omitempty"`
	ServerNames      []string `json:"server_names,omitempty"`
	Dest             string   `json:"dest,omitempty"`
	ServerPort       string   `json:"server_port,omitempty"`
	PrivateKey       string   `json:"private_key,omitempty"`
	ShortID          string   `json:"short_id,omitempty"`
	ShortIDs         []string `json:"short_ids,omitempty"`
	CertMode         string   `json:"cert_mode,omitempty"`
	CertFile         string   `json:"cert_file,omitempty"`
	KeyFile          string   `json:"key_file,omitempty"`
	TLSCert          string   `json:"tls_cert,omitempty"`
	TLSKey           string   `json:"tls_key,omitempty"`
	Provider         string   `json:"provider,omitempty"`
	DNSEnv           string   `json:"dns_env,omitempty"`
	RejectUnknownSNI string   `json:"reject_unknown_sni,omitempty"`
	ECHKey           string   `json:"ech_key,omitempty"`
}

// BaseConfig is the common node config block.
type BaseConfig struct {
	PushInterval           int32 `json:"push_interval"`
	PullInterval           int32 `json:"pull_interval"`
	DeviceOnlineMinTraffic int64 `json:"device_online_min_traffic"`
	NodeReportMinTraffic   int64 `json:"node_report_min_traffic"`
}

// PortBinding is one Mieru port binding.
type PortBinding struct {
	Port      int    `json:"port,omitempty"`
	PortRange string `json:"portRange,omitempty"`
	Protocol  string `json:"protocol"`
}

// AuditRule is the audit rule payload consumed by the v2node core through
// /api/v1/server/UniProxy/audit. v2node accepts log, block and ban; soga's
// audit endpoint keeps receiving block rules only.
type AuditRule struct {
	ID     int64    `json:"id"`
	Action string   `json:"action"`
	Match  []string `json:"match"`
}

// AuditRecord is one aggregated audit hit reported by a v2node core.
type AuditRecord struct {
	UserID  int64  `json:"user_id"`
	RuleID  int64  `json:"rule_id"`
	Action  string `json:"action"`
	Target  string `json:"target"`
	Network string `json:"network"`
	IP      string `json:"ip"`
	Count   int64  `json:"count"`
	Time    int64  `json:"time"`
}

// Metrics is the subset of the v2node host metrics heartbeat the panel can
// use. The node sends more fields (cpu_cores, network counters, public
// addresses); they are intentionally not decoded or retained.
type Metrics struct {
	CPU       float64 `json:"cpu"`
	MemUsed   uint64  `json:"mem_used"`
	MemTotal  uint64  `json:"mem_total"`
	DiskUsed  uint64  `json:"disk_used"`
	DiskTotal uint64  `json:"disk_total"`
	Uptime    uint64  `json:"uptime"`
}
