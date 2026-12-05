package config

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-sql-driver/mysql"
)

type Config struct {
	Environment     string
	ConfigPath      string
	Addr            string
	DBDSN           string
	DBServerDSN     string
	DBInitDSN       string
	DBName          string
	SessionSecret   string
	SecretGenerated bool
	AppOrigins      []string
	CookieSecure    bool
	TrustProxy      bool
	StorageDir      string
	WebDist         string
	AdminSessionTTL time.Duration
	AdminInitUser   string
	AdminInitPass   string
	DevLogin        bool
	AutoInit        bool
	SeedDemo        bool
	MaxImageBytes   int64
	MaxAttachBytes  int64
}

var databaseNamePattern = regexp.MustCompile(`^[A-Za-z0-9_]{1,64}$`)

// Load keeps environment-based loading for development tools and tests.
func Load() (Config, error) {
	return LoadFile("")
}

// LoadFile loads config.env. An explicit path must exist; an empty path searches
// the working directory and the executable directory.
func LoadFile(explicitPath string) (Config, error) {
	path, fileValues, err := findConfig(explicitPath)
	if err != nil {
		return Config{}, err
	}
	get := func(key, fallback string) string {
		if value := strings.TrimSpace(os.Getenv(key)); value != "" {
			return value
		}
		if value, ok := fileValues[key]; ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
		return fallback
	}

	env := get("APP_ENV", "development")
	if env != "development" && env != "production" {
		return Config{}, errors.New("APP_ENV must be development or production")
	}

	dsn := get("DB_DSN", "")
	var mysqlConfig *mysql.Config
	if dsn == "" {
		host := get("DB_HOST", "127.0.0.1")
		port := get("DB_PORT", "3306")
		name := get("DB_NAME", "stacknote")
		user := get("DB_USER", "root")
		password := get("DB_PASSWORD", "")
		if !databaseNamePattern.MatchString(name) {
			return Config{}, errors.New("DB_NAME may only contain letters, numbers and underscores")
		}
		portNumber, err := strconv.Atoi(port)
		if err != nil || portNumber < 1 || portNumber > 65535 {
			return Config{}, errors.New("DB_PORT must be between 1 and 65535")
		}
		mysqlConfig = mysql.NewConfig()
		mysqlConfig.User = user
		mysqlConfig.Passwd = password
		mysqlConfig.Net = "tcp"
		mysqlConfig.Addr = host + ":" + port
		mysqlConfig.DBName = name
		mysqlConfig.ParseTime = true
		mysqlConfig.Loc = time.Local
		mysqlConfig.Timeout = 5 * time.Second
		mysqlConfig.ReadTimeout = 10 * time.Second
		mysqlConfig.WriteTimeout = 10 * time.Second
		mysqlConfig.Params = map[string]string{"charset": "utf8mb4"}
		dsn = mysqlConfig.FormatDSN()
	} else {
		parsed, err := mysql.ParseDSN(dsn)
		if err != nil {
			return Config{}, errors.New("DB_DSN is invalid")
		}
		if parsed.DBName == "" || !databaseNamePattern.MatchString(parsed.DBName) {
			return Config{}, errors.New("DB_DSN must include a safe database name")
		}
		parsed.ParseTime = true
		if parsed.Loc == nil {
			parsed.Loc = time.Local
		}
		if parsed.Params == nil {
			parsed.Params = map[string]string{}
		}
		if _, ok := parsed.Params["charset"]; !ok {
			parsed.Params["charset"] = "utf8mb4"
		}
		mysqlConfig = parsed
		dsn = parsed.FormatDSN()
	}
	if mysqlConfig == nil || mysqlConfig.DBName == "" {
		return Config{}, errors.New("database name is required")
	}
	mysqlConfig.MultiStatements = false
	dsn = mysqlConfig.FormatDSN()

	appPort, err := envInt(get, "APP_PORT", 8080, 1, 65535)
	if err != nil {
		return Config{}, err
	}
	appAddr := get("APP_ADDR", "")
	if appAddr == "" {
		appAddr = get("APP_BIND", "127.0.0.1") + ":" + strconv.Itoa(appPort)
	}

	secret := get("SESSION_SECRET", "")
	generated := false
	if secret == "" || strings.EqualFold(secret, "auto") {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return Config{}, fmt.Errorf("generate session secret: %w", err)
		}
		secret = hex.EncodeToString(raw)
		generated = true
	} else if len(secret) < 32 {
		return Config{}, errors.New("SESSION_SECRET must contain at least 32 characters or use auto")
	}

	cookieSecure, err := envBool(get, "COOKIE_SECURE", env == "production")
	if err != nil {
		return Config{}, err
	}
	if env == "production" && !cookieSecure {
		return Config{}, errors.New("COOKIE_SECURE must be true when APP_ENV=production")
	}
	trustProxy, err := envBool(get, "TRUST_PROXY", env == "production")
	if err != nil {
		return Config{}, err
	}
	devLogin, err := envBool(get, "DEV_LOGIN", false)
	if err != nil {
		return Config{}, err
	}
	if env == "production" && devLogin {
		return Config{}, errors.New("DEV_LOGIN is a local-development-only bypass and must be false when APP_ENV=production")
	}
	autoInit, err := envBool(get, "DB_AUTO_INIT", true)
	if err != nil {
		return Config{}, err
	}
	seedDemo, err := envBool(get, "SEED_DEMO", false)
	if err != nil {
		return Config{}, err
	}
	ttlHours, err := envInt(get, "ADMIN_SESSION_HOURS", 12, 1, 72)
	if err != nil {
		return Config{}, err
	}
	maxImage, err := envInt64(get, "MAX_IMAGE_BYTES", 15<<20, 1<<20, 50<<20)
	if err != nil {
		return Config{}, err
	}
	maxAttachment, err := envInt64(get, "MAX_ATTACHMENT_BYTES", 100<<20, 1<<20, 500<<20)
	if err != nil {
		return Config{}, err
	}

	adminUser := get("ADMIN_USERNAME", get("ADMIN_INIT_USERNAME", ""))
	adminPass := get("ADMIN_PASSWORD", get("ADMIN_INIT_PASSWORD", ""))
	if (adminUser == "") != (adminPass == "") {
		return Config{}, errors.New("ADMIN_USERNAME and ADMIN_PASSWORD must be set together")
	}
	// 账号长度按字符数校验，与登录入口保持一致：按字节校验会让多字节账号
	// 通过初始化却永远登录不上（bcrypt 只限制密码 72 字节，账号没有该限制）。
	if adminUser != "" && (utf8.RuneCountInString(adminUser) < 3 || utf8.RuneCountInString(adminUser) > 64) {
		return Config{}, errors.New("ADMIN_USERNAME must contain 3-64 characters")
	}
	if adminPass != "" && (len(adminPass) < 12 || len(adminPass) > 72) {
		return Config{}, errors.New("ADMIN_PASSWORD must contain 12-72 characters")
	}
	if env == "production" && (strings.Contains(dsn, "REPLACE_WITH_") || strings.Contains(adminPass, "REPLACE_WITH_") || strings.Contains(secret, "REPLACE_WITH_")) {
		return Config{}, errors.New("replace REPLACE_WITH_ placeholders in config.env before production startup")
	}
	if env == "production" {
		// 生产环境拒绝空密码与 root 账号：前者会让 MySQL 同机其他进程直连，
		// 后者把建库所需的全部权限暴露给应用。
		if strings.TrimSpace(mysqlConfig.Passwd) == "" {
			return Config{}, errors.New("DB_PASSWORD must not be empty when APP_ENV=production")
		}
		if strings.EqualFold(strings.TrimSpace(mysqlConfig.User), "root") {
			return Config{}, errors.New("DB_USER must not be root when APP_ENV=production; create a least-privilege database user")
		}
	}

	servers := mysqlConfig.Clone()
	servers.DBName = ""
	servers.MultiStatements = false
	initializer := mysqlConfig.Clone()
	initializer.MultiStatements = true

	origins := splitNonEmpty(get("APP_ORIGINS", get("APP_ORIGIN", "")))

	return Config{
		Environment:     env,
		ConfigPath:      path,
		Addr:            appAddr,
		DBDSN:           dsn,
		DBServerDSN:     servers.FormatDSN(),
		DBInitDSN:       initializer.FormatDSN(),
		DBName:          mysqlConfig.DBName,
		SessionSecret:   secret,
		SecretGenerated: generated,
		AppOrigins:      origins,
		CookieSecure:    cookieSecure,
		TrustProxy:      trustProxy,
		StorageDir:      get("STORAGE_DIR", "./data"),
		WebDist:         get("WEB_DIST", ""),
		AdminSessionTTL: time.Duration(ttlHours) * time.Hour,
		AdminInitUser:   adminUser,
		AdminInitPass:   adminPass,
		DevLogin:        devLogin,
		AutoInit:        autoInit,
		SeedDemo:        seedDemo,
		MaxImageBytes:   maxImage,
		MaxAttachBytes:  maxAttachment,
	}, nil
}

func findConfig(explicit string) (string, map[string]string, error) {
	if explicit != "" {
		values, err := readConfigFile(explicit)
		if err != nil {
			return "", nil, err
		}
		return explicit, values, nil
	}
	candidates := []string{}
	if value := strings.TrimSpace(os.Getenv("STACKNOTE_CONFIG")); value != "" {
		candidates = append(candidates, value)
	}
	candidates = append(candidates, "config.env")
	if executable, err := os.Executable(); err == nil {
		candidates = append(candidates, filepath.Join(filepath.Dir(executable), "config.env"))
	}
	seen := map[string]struct{}{}
	for _, candidate := range candidates {
		absolute, err := filepath.Abs(candidate)
		if err != nil {
			continue
		}
		if _, ok := seen[absolute]; ok {
			continue
		}
		seen[absolute] = struct{}{}
		values, err := readConfigFile(absolute)
		if err == nil {
			return absolute, values, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", nil, err
		}
	}
	return "", map[string]string{}, nil
}

func readConfigFile(path string) (map[string]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	values := map[string]string{}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64<<10), 1<<20)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(strings.TrimPrefix(scanner.Text(), "\uFEFF"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, fmt.Errorf("%s line %d must use KEY=VALUE", path, lineNumber)
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, fmt.Errorf("%s line %d has an empty key", path, lineNumber)
		}
		value = strings.TrimSpace(value)
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		values[key] = value
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return values, nil
}

func envBool(get func(string, string) string, key string, fallback bool) (bool, error) {
	value := strings.TrimSpace(get(key, ""))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(value)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false", key)
	}
	return parsed, nil
}

func envInt(get func(string, string) string, key string, fallback, min, max int) (int, error) {
	value := strings.TrimSpace(get(key, ""))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < min || parsed > max {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, min, max)
	}
	return parsed, nil
}

func envInt64(get func(string, string) string, key string, fallback, min, max int64) (int64, error) {
	value := strings.TrimSpace(get(key, ""))
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < min || parsed > max {
		return 0, fmt.Errorf("%s must be an integer between %d and %d", key, min, max)
	}
	return parsed, nil
}

func splitNonEmpty(value string) []string {
	var result []string
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			result = append(result, strings.TrimRight(item, "/"))
		}
	}
	return result
}
