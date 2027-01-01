package service

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
	"github.com/robfig/cron/v3"

	"goboard/internal/httpx"
	"goboard/internal/publicnet"
)

// BackupSettings 是自动备份与上传到 S3 兼容存储的设置。
type BackupSettings struct {
	Enabled bool `json:"enabled"`
	// Schedule 是自动备份的频率：hours（每 N 小时）、daily（每天）、weekly（每周）、cron（自定义）
	Schedule string `json:"schedule"`
	// IntervalHours 是 hours 模式的间隔小时数
	IntervalHours int32 `json:"interval_hours"`
	// Weekday 是 weekly 模式的星期，0 为周日，6 为周六
	Weekday int8 `json:"weekday"`
	// Time 是 daily/weekly 模式的时间，格式为 HH:MM，使用服务器的时区
	Time string `json:"time"`
	// Cron 是 cron 模式的 5 段表达式
	Cron string `json:"cron"`
	// Keep 是本地保留的份数
	Keep int32 `json:"keep"`

	UploadEnabled bool   `json:"upload_enabled"`
	Endpoint      string `json:"endpoint"`
	// Region 为空时向存储服务查询
	Region string `json:"region"`
	Bucket string `json:"bucket"`
	// Prefix 是存储中的目录
	Prefix    string `json:"prefix"`
	AccessKey string `json:"access_key"`
	SecretKey Secret `json:"secret_key"`
}

// 自动备份频率。旧的配置只有 time，没有 schedule，按 daily 处理。
const (
	BackupScheduleHours  = "hours"
	BackupScheduleDaily  = "daily"
	BackupScheduleWeekly = "weekly"
	BackupScheduleCron   = "cron"
)

const backupTimeFormat = "15:04"

var (
	bucketPattern = regexp.MustCompile(`^(|[a-z0-9][a-z0-9._-]{1,61}[a-z0-9])$`)
	regionPattern = regexp.MustCompile(`^[A-Za-z0-9-]{0,64}$`)
	prefixPattern = regexp.MustCompile(`^(|[A-Za-z0-9_-][A-Za-z0-9_.-]*(/[A-Za-z0-9_-][A-Za-z0-9_.-]*)*)$`)
	// 自定义 Cron 只接受标准 5 段表达式（分、时、日、月、周），不接受 @ 描述符。
	backupCronParser = cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
)

func (s *BackupSettings) destination() destination {
	return destination{httpx.Term("存储服务地址"), hostname(s.Endpoint), []boundSecret{{httpx.Term("访问密钥"), &s.SecretKey}}}
}

func (s *BackupSettings) normalize() error {
	s.Schedule = strings.ToLower(strings.TrimSpace(s.Schedule))
	switch s.Schedule {
	case "":
		s.Schedule = BackupScheduleDaily
	case "hourly", "every_hour":
		s.Schedule = BackupScheduleHours
		s.IntervalHours = 1
	case "every_hours", "every-hours", "interval":
		s.Schedule = BackupScheduleHours
	case "day", "every_day":
		s.Schedule = BackupScheduleDaily
	case "week", "every_week":
		s.Schedule = BackupScheduleWeekly
	case "custom", "custom_cron":
		s.Schedule = BackupScheduleCron
	}
	at, err := time.Parse(backupTimeFormat, s.Time)
	if err != nil {
		return httpx.Invalid("备份时间格式应为 HH:MM")
	}
	// hours 和 cron 不使用 time，但仍统一格式，避免旧配置切换频率后留下无法解析的值。
	s.Time = at.Format(backupTimeFormat)
	switch s.Schedule {
	case BackupScheduleHours:
		if s.IntervalHours < 1 || s.IntervalHours > 23 {
			return httpx.Invalid("备份间隔应为 1 到 23 小时")
		}
	case BackupScheduleDaily:
	case BackupScheduleWeekly:
		if s.Weekday < 0 || s.Weekday > 6 {
			return httpx.Invalid("备份星期不正确")
		}
	case BackupScheduleCron:
		s.Cron = strings.Join(strings.Fields(s.Cron), " ")
		if s.Cron == "" {
			return httpx.Invalid("请填写 Cron 表达式")
		}
		spec, err := parseBackupCron(s.Cron)
		if err != nil || spec.Next(time.Now()).IsZero() {
			return httpx.Invalid("Cron 表达式不正确")
		}
	default:
		return httpx.Invalid("备份计划不正确")
	}
	if err := inRange("保留份数", int64(s.Keep), 1, 100); err != nil {
		return err
	}
	if !normalizeOrigin(&s.Endpoint) {
		return httpx.Invalid("存储服务地址格式应为 https://域名")
	}
	s.Region, s.Bucket = strings.TrimSpace(s.Region), strings.TrimSpace(s.Bucket)
	s.Prefix = strings.Trim(strings.TrimSpace(s.Prefix), "/")
	if !regionPattern.MatchString(s.Region) {
		return httpx.Invalid("存储区域不正确")
	}
	if !bucketPattern.MatchString(s.Bucket) {
		return httpx.Invalid("存储桶名称不正确")
	}
	if len(s.Prefix) > 200 || !prefixPattern.MatchString(s.Prefix) {
		return httpx.Invalid("存储目录只能包含字母、数字、下划线、连字符、点和斜杠")
	}
	if err := normalizeText("访问密钥 ID", &s.AccessKey, 256); err != nil {
		return err
	}
	if s.UploadEnabled && (s.Endpoint == "" || s.Bucket == "" || s.AccessKey == "" || s.SecretKey == "") {
		return httpx.Invalid("开启上传前需要填写存储服务地址、存储桶和密钥")
	}
	return nil
}

func parseBackupCron(spec string) (*cron.SpecSchedule, error) {
	schedule, err := backupCronParser.Parse(spec)
	if err != nil {
		return nil, err
	}
	out, ok := schedule.(*cron.SpecSchedule)
	if !ok {
		return nil, errors.New("备份 Cron 解析结果不正确")
	}
	return out, nil
}

// cronExpression 把界面上的频率选项转换成标准 5 段 Cron 表达式。
func (s *BackupSettings) cronExpression() (string, error) {
	at, err := time.Parse(backupTimeFormat, s.Time)
	if err != nil {
		return "", httpx.Invalid("备份时间格式应为 HH:MM")
	}
	switch s.Schedule {
	case "", BackupScheduleDaily:
		return fmt.Sprintf("%d %d * * *", at.Minute(), at.Hour()), nil
	case BackupScheduleHours:
		return fmt.Sprintf("0 */%d * * *", s.IntervalHours), nil
	case BackupScheduleWeekly:
		return fmt.Sprintf("%d %d * * %d", at.Minute(), at.Hour(), s.Weekday), nil
	case BackupScheduleCron:
		return s.Cron, nil
	default:
		return "", httpx.Invalid("备份计划不正确")
	}
}

// lastDue 返回不晚于 now 的最近一次备份时间，按 now 的时区计算。
// 所有频率都先转换成 Cron 表达式，再用同一个规则计算，避免各处时间边界不一致。
func (s *BackupSettings) lastDue(now time.Time) time.Time {
	expression, err := s.cronExpression()
	if err != nil {
		return time.Time{}
	}
	schedule, err := parseBackupCron(expression)
	if err != nil {
		return time.Time{}
	}
	window := previousBackupWindow(schedule)
	start := now.Add(-window)
	next := schedule.Next(start)
	var due time.Time
	for !next.IsZero() && !next.After(now) {
		due = next
		next = schedule.Next(next)
	}
	return due
}

// previousBackupWindow 选择足够覆盖最长间隔的回溯窗口。
// 按月/日/星期限制的表达式间隔可能超过一个月；只限制小时或分钟时窗口更小。
func previousBackupWindow(s *cron.SpecSchedule) time.Duration {
	switch {
	case !allCronBits(s.Month, 1, 12):
		return 5 * 366 * 24 * time.Hour
	case !allCronBits(s.Dom, 1, 31):
		return 63 * 24 * time.Hour
	case !allCronBits(s.Dow, 0, 6):
		return 8 * 24 * time.Hour
	case !allCronBits(s.Hour, 0, 23):
		return 25 * time.Hour
	case !allCronBits(s.Minute, 0, 59):
		return 61 * time.Minute
	default:
		return 2 * time.Minute
	}
}

func allCronBits(bits uint64, min, max uint) bool {
	var mask uint64
	for i := min; i <= max; i++ {
		mask |= 1 << i
	}
	return bits&mask == mask
}

func (b *Backups) upload(ctx context.Context, s BackupSettings, name string) error {
	endpoint, err := url.Parse(s.Endpoint)
	if err != nil {
		return err
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds: credentials.NewStaticV4(s.AccessKey, string(s.SecretKey), ""), Secure: endpoint.Scheme == "https",
		Region: s.Region, Transport: b.transport,
	})
	if err != nil {
		return err
	}
	_, err = client.FPutObject(ctx, s.Bucket, path.Join(s.Prefix, name), b.Path(name), minio.PutObjectOptions{ContentType: "application/gzip"})
	return err
}

// uploadDetail 说明上传失败的原因，前端按这里的文字翻译；其他原因返回存储服务给出的信息。
func (*Backups) uploadDetail(err error) string {
	var dns *net.DNSError
	var network net.Error
	switch {
	case errors.Is(err, context.Canceled):
		return "上传被中断"
	case errors.Is(err, publicnet.ErrPrivate):
		return "不允许连接内网地址"
	case errors.As(err, &dns) && dns.IsNotFound:
		return "找不到存储服务的域名"
	case errors.As(err, &network) && network.Timeout():
		return "连接存储服务超时"
	case errors.Is(err, syscall.ECONNREFUSED):
		return "存储服务拒绝连接"
	}
	switch minio.ToErrorResponse(err).Code {
	case "AccessDenied", "InvalidAccessKeyId", "SignatureDoesNotMatch":
		return "密钥不正确，或没有写入权限"
	case "NoSuchBucket":
		return "存储桶不存在"
	default:
		return err.Error()
	}
}
