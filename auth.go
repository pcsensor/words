package main

import (
	"bufio"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	authCookieName    = "ciyu_session"
	pbkdf2Iterations  = 600000
	authSaltBytes     = 16
	authKeyBytes      = 32
	authSecretBytes   = 32
	passwordMinRunes  = 12
	passwordMaxRunes  = 256
	usernameMaxRunes  = 64
	sessionTTL        = 7 * 24 * time.Hour
	loginMaxFailures  = 5
	loginWindow       = 10 * time.Minute
	loginLockDuration = 10 * time.Minute
)

type AuthConfig struct {
	Username      string `json:"username"`
	Salt          string `json:"salt"`
	Iterations    int    `json:"iterations"`
	Hash          string `json:"hash"`
	SessionSecret string `json:"sessionSecret"`
}

type sessionPayload struct {
	Username string `json:"u"`
	IssuedAt int64  `json:"iat"`
	Expires  int64  `json:"exp"`
}

type loginAttempt struct {
	Count       int
	First       time.Time
	LockedUntil time.Time
}

var errInvalidAuth = errors.New("登录配置无效")

func validateUsername(username string) error {
	username = strings.TrimSpace(username)
	if username == "" || len([]rune(username)) > usernameMaxRunes || strings.ContainsAny(username, " \t\r\n:：") {
		return errors.New("用户名无效：请输入 1 至 64 个字符，且不能包含空格或冒号")
	}
	for _, r := range username {
		if r < 0x20 || r == 0x7f {
			return errors.New("用户名无效：不能包含控制字符")
		}
	}
	return nil
}

func validatePassword(password string) error {
	n := len([]rune(password))
	if n < passwordMinRunes || n > passwordMaxRunes {
		return fmt.Errorf("密码长度须为 %d 至 %d 个字符", passwordMinRunes, passwordMaxRunes)
	}
	return nil
}

func (c *AuthConfig) validate() error {
	if c == nil || validateUsername(c.Username) != nil {
		return errInvalidAuth
	}
	if c.Iterations < 100000 || c.Iterations > 5000000 {
		return errInvalidAuth
	}
	salt, err := base64.StdEncoding.DecodeString(c.Salt)
	if err != nil || len(salt) < 16 || len(salt) > 64 {
		return errInvalidAuth
	}
	hash, err := base64.StdEncoding.DecodeString(c.Hash)
	if err != nil || len(hash) != authKeyBytes {
		return errInvalidAuth
	}
	secret, err := base64.StdEncoding.DecodeString(c.SessionSecret)
	if err != nil || len(secret) < 32 || len(secret) > 64 {
		return errInvalidAuth
	}
	return nil
}

func derivePasswordKey(password string, salt []byte, iterations int) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, iterations, authKeyBytes)
}

func randomBase64(n int) (string, []byte, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	return base64.StdEncoding.EncodeToString(b), b, nil
}

func newAuthConfig(username, password string) (*AuthConfig, error) {
	username = strings.TrimSpace(username)
	if err := validateUsername(username); err != nil {
		return nil, err
	}
	if err := validatePassword(password); err != nil {
		return nil, err
	}
	saltText, salt, err := randomBase64(authSaltBytes)
	if err != nil {
		return nil, err
	}
	secretText, _, err := randomBase64(authSecretBytes)
	if err != nil {
		return nil, err
	}
	hash, err := derivePasswordKey(password, salt, pbkdf2Iterations)
	if err != nil {
		return nil, err
	}
	return &AuthConfig{
		Username: username, Salt: saltText, Iterations: pbkdf2Iterations,
		Hash: base64.StdEncoding.EncodeToString(hash), SessionSecret: secretText,
	}, nil
}

func writeAuthConfig(path string, cfg *AuthConfig) error {
	if err := cfg.validate(); err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	data, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	f, err := os.CreateTemp(dir, ".auth-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func loadAuthConfig(path string) (*AuthConfig, bool, error) {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	defer f.Close()
	dec := json.NewDecoder(f)
	dec.DisallowUnknownFields()
	var cfg AuthConfig
	if err := dec.Decode(&cfg); err != nil {
		return nil, false, errInvalidAuth
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, false, errInvalidAuth
	}
	if err := cfg.validate(); err != nil {
		return nil, false, err
	}
	return &cfg, true, nil
}

func (c *AuthConfig) verify(username, password string) bool {
	salt, saltErr := base64.StdEncoding.DecodeString(c.Salt)
	expected, hashErr := base64.StdEncoding.DecodeString(c.Hash)
	derived, keyErr := derivePasswordKey(password, salt, c.Iterations)
	userOK := subtle.ConstantTimeCompare([]byte(username), []byte(c.Username)) == 1
	passOK := saltErr == nil && hashErr == nil && keyErr == nil && subtle.ConstantTimeCompare(derived, expected) == 1
	return userOK && passOK
}

func (c *AuthConfig) sessionToken(now time.Time) (string, time.Time, error) {
	secret, err := base64.StdEncoding.DecodeString(c.SessionSecret)
	if err != nil {
		return "", time.Time{}, errInvalidAuth
	}
	exp := now.Add(sessionTTL)
	payload, err := json.Marshal(sessionPayload{Username: c.Username, IssuedAt: now.Unix(), Expires: exp.Unix()})
	if err != nil {
		return "", time.Time{}, err
	}
	body := "v1." + base64.RawURLEncoding.EncodeToString(payload)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(body))
	token := body + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return token, exp, nil
}

func (c *AuthConfig) validSession(token string, now time.Time) bool {
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "v1" {
		return false
	}
	secret, err := base64.StdEncoding.DecodeString(c.SessionSecret)
	if err != nil {
		return false
	}
	body := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(body))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(expected), []byte(parts[2])) != 1 {
		return false
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return false
	}
	var payload sessionPayload
	if err := json.Unmarshal(raw, &payload); err != nil || payload.Username != c.Username {
		return false
	}
	nowUnix := now.Unix()
	return payload.Expires > nowUnix && payload.IssuedAt <= nowUnix+60
}

func (s *Server) validSession(r *http.Request, cfg *AuthConfig) bool {
	cookie, err := r.Cookie(authCookieName)
	if err != nil || cookie.Value == "" {
		return false
	}
	return cfg.validSession(cookie.Value, time.Now())
}

func isLoopbackHost(host string) bool {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackRequest(r *http.Request) bool {
	if !isLoopbackHost(r.Host) {
		return false
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(strings.Split(r.Header.Get("X-Forwarded-Proto"), ",")[0]), "https")
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name: authCookieName, Value: token, Path: "/", MaxAge: int(time.Until(exp).Seconds()),
		HttpOnly: true, Secure: isHTTPSRequest(r), SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name: authCookieName, Value: "", Path: "/", MaxAge: -1,
		Expires: time.Unix(0, 0), HttpOnly: true, Secure: isHTTPSRequest(r), SameSite: http.SameSiteLaxMode,
	})
}

func writeAuthJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func sanitizeNext(next string) string {
	if next == "" || strings.Contains(next, "\\") || strings.HasPrefix(next, "//") {
		return "/"
	}
	u, err := url.Parse(next)
	if err != nil || u.Scheme != "" || u.Host != "" || !strings.HasPrefix(u.Path, "/") || strings.HasPrefix(u.Path, "//") {
		return "/"
	}
	if u.Path == "/login" || u.Path == "/api/login" || u.Path == "/api/logout" {
		return "/"
	}
	out := u.Path
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	if u.Fragment != "" {
		out += "#" + u.Fragment
	}
	return out
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}

func (s *Server) loginLocked(key string, now time.Time) (bool, int) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginAttempts == nil {
		return false, 0
	}
	st := s.loginAttempts[key]
	if st == nil || st.LockedUntil.IsZero() {
		return false, 0
	}
	if now.Before(st.LockedUntil) {
		return true, int(st.LockedUntil.Sub(now).Seconds()) + 1
	}
	delete(s.loginAttempts, key)
	return false, 0
}

func (s *Server) recordLoginFailure(key string, now time.Time) (bool, int) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginAttempts == nil {
		s.loginAttempts = map[string]*loginAttempt{}
	}
	st := s.loginAttempts[key]
	if st != nil && !st.LockedUntil.IsZero() {
		if now.Before(st.LockedUntil) {
			return true, int(st.LockedUntil.Sub(now).Seconds()) + 1
		}
		delete(s.loginAttempts, key)
		st = nil
	}
	if st == nil || now.Sub(st.First) > loginWindow {
		st = &loginAttempt{First: now}
		s.loginAttempts[key] = st
	}
	st.Count++
	if st.Count >= loginMaxFailures {
		st.LockedUntil = now.Add(loginLockDuration)
		st.Count = 0
		st.First = st.LockedUntil
		return true, int(loginLockDuration.Seconds())
	}
	return false, 0
}

func (s *Server) clearLoginFailures(key string) {
	s.loginMu.Lock()
	defer s.loginMu.Unlock()
	if s.loginAttempts != nil {
		delete(s.loginAttempts, key)
	}
}

func (s *Server) authStatus(w http.ResponseWriter, r *http.Request) {
	cfg, exists, err := loadAuthConfig(s.authPath)
	if err != nil {
		writeAuthJSON(w, http.StatusInternalServerError, map[string]any{"configured": false, "authenticated": false, "error": "登录配置无效"})
		return
	}
	authenticated := false
	if exists {
		authenticated = s.validSession(r, cfg)
	} else {
		authenticated = isLoopbackRequest(r)
	}
	writeAuthJSON(w, http.StatusOK, map[string]any{"configured": exists, "authenticated": authenticated})
}

func (s *Server) loginPage(w http.ResponseWriter, r *http.Request) {
	data, err := assets.ReadFile("web/login.html")
	if err != nil {
		http.Error(w, "登录页面不可用", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(data)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	cfg, exists, err := loadAuthConfig(s.authPath)
	if err != nil {
		writeAuthJSON(w, http.StatusInternalServerError, map[string]any{"error": "登录配置无效，请通过服务端命令重新设置"})
		return
	}
	type loginRequest struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Next     string `json:"next,omitempty"`
	}
	if !exists {
		if isLoopbackRequest(r) {
			writeAuthJSON(w, http.StatusOK, map[string]any{"ok": true, "next": "/"})
			return
		}
		writeAuthJSON(w, http.StatusServiceUnavailable, map[string]any{"error": "尚未设置登录账号，请先通过服务端命令设置用户名和密码"})
		return
	}
	if !strings.HasPrefix(strings.ToLower(r.Header.Get("Content-Type")), "application/json") {
		writeAuthJSON(w, http.StatusUnsupportedMediaType, map[string]any{"error": "需要 JSON"})
		return
	}
	var req loginRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
		writeAuthJSON(w, http.StatusBadRequest, map[string]any{"error": "请求格式有误"})
		return
	}
	key := clientIP(r)
	now := time.Now()
	if locked, retry := s.loginLocked(key, now); locked {
		w.Header().Set("Retry-After", fmt.Sprint(retry))
		writeAuthJSON(w, http.StatusTooManyRequests, map[string]any{"error": "登录尝试过多，请稍后再试"})
		return
	}
	if len([]rune(req.Username)) > usernameMaxRunes || len([]rune(req.Password)) > passwordMaxRunes || !cfg.verify(req.Username, req.Password) {
		if locked, retry := s.recordLoginFailure(key, now); locked {
			w.Header().Set("Retry-After", fmt.Sprint(retry))
			writeAuthJSON(w, http.StatusTooManyRequests, map[string]any{"error": "登录尝试过多，请稍后再试"})
			return
		}
		writeAuthJSON(w, http.StatusUnauthorized, map[string]any{"error": "用户名或密码错误"})
		return
	}
	s.clearLoginFailures(key)
	token, exp, err := cfg.sessionToken(now)
	if err != nil {
		writeAuthJSON(w, http.StatusInternalServerError, map[string]any{"error": "登录失败，请稍后重试"})
		return
	}
	setSessionCookie(w, r, token, exp)
	writeAuthJSON(w, http.StatusOK, map[string]any{"ok": true, "next": sanitizeNext(req.Next)})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	clearSessionCookie(w, r)
	writeAuthJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func isPublicAuthPath(r *http.Request) bool {
	switch r.URL.Path {
	case "/login", "/style.css", "/login.css", "/art.js", "/login.js", "/logo.svg":
		return r.Method == http.MethodGet
	case "/api/auth/status":
		return r.Method == http.MethodGet
	case "/api/login", "/api/logout":
		return r.Method == http.MethodPost
	}
	return false
}

func readLine(reader *bufio.Reader) (string, error) {
	line, err := reader.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}

func credentialUsage(command string, out io.Writer) {
	switch command {
	case "set-password":
		fmt.Fprintf(out, "用法: %s [-password 密码 | -password-stdin]\n  保留当前用户名，只修改密码（建议直接运行并按提示交互输入）。\n", command)
	case "set-username":
		fmt.Fprintf(out, "用法: %s [-username 新用户名]\n  保留当前密码，只修改用户名；已有登录会话会失效（建议直接运行并按提示输入）。\n", command)
	default:
		fmt.Fprintf(out, "用法: %s [-username 用户名] [-password 密码 | -password-stdin]\n  设置或修改登录用户名和密码（建议直接运行并按提示交互输入）。\n", command)
	}
}

func runCredentialCommand(command string, args []string, dir string, in io.Reader, out io.Writer) error {
	fs := flag.NewFlagSet(command, flag.ContinueOnError)
	fs.SetOutput(out)
	fs.Usage = func() { credentialUsage(command, out) }
	var usernameFlag, passwordFlag string
	var passwordStdin bool
	fs.StringVar(&usernameFlag, "username", "", "用户名")
	fs.StringVar(&passwordFlag, "password", "", "密码（不推荐在命令行明文传入）")
	fs.BoolVar(&passwordStdin, "password-stdin", false, "从标准输入读取密码和确认密码")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("多余参数: %s", strings.Join(fs.Args(), " "))
	}
	if passwordFlag != "" && passwordStdin {
		return errors.New("-password 与 -password-stdin 不能同时使用")
	}
	if command == "set-password" && usernameFlag != "" {
		return errors.New("set-password 不接受 -username，用户名保持不变")
	}
	if command == "set-username" && (passwordFlag != "" || passwordStdin) {
		return errors.New("set-username 不接受密码参数，密码保持不变")
	}
	path := filepath.Join(dir, "auth.json")
	var existing *AuthConfig
	if command != "set-auth" {
		cfg, exists, err := loadAuthConfig(path)
		if err != nil {
			return err
		}
		if !exists {
			return errors.New("尚未设置登录账号，请先运行 set-auth 设置用户名和密码")
		}
		existing = cfg
	}
	reader := bufio.NewReader(in)
	var file *os.File
	if f, ok := in.(*os.File); ok {
		file = f
	}
	promptUsername := func() (string, error) {
		fmt.Fprint(out, "用户名: ")
		line, err := readLine(reader)
		if err != nil {
			return "", fmt.Errorf("读取用户名失败: %w", err)
		}
		return strings.TrimSpace(line), nil
	}
	getPassword := func() (string, error) {
		var first, confirm string
		var err error
		if passwordStdin {
			fmt.Fprint(out, "密码: ")
			first, err = readLine(reader)
			if err != nil {
				return "", fmt.Errorf("读取密码失败: %w", err)
			}
			fmt.Fprint(out, "确认密码: ")
			confirm, err = readLine(reader)
		} else {
			fmt.Fprint(out, "密码: ")
			first, err = readSecretLine(reader, out, file)
			if err != nil {
				return "", fmt.Errorf("读取密码失败: %w", err)
			}
			fmt.Fprint(out, "确认密码: ")
			confirm, err = readSecretLine(reader, out, file)
		}
		if err != nil {
			return "", fmt.Errorf("读取确认密码失败: %w", err)
		}
		if first != confirm {
			return "", errors.New("两次输入的密码不一致")
		}
		return first, nil
	}

	var cfg *AuthConfig
	switch command {
	case "set-username":
		username := strings.TrimSpace(usernameFlag)
		if username == "" {
			var err error
			username, err = promptUsername()
			if err != nil {
				return err
			}
		}
		if err := validateUsername(username); err != nil {
			return err
		}
		secretText, _, err := randomBase64(authSecretBytes)
		if err != nil {
			return err
		}
		cfg = &AuthConfig{Username: username, Salt: existing.Salt, Iterations: existing.Iterations, Hash: existing.Hash, SessionSecret: secretText}
	case "set-password":
		password := passwordFlag
		if password == "" {
			var err error
			password, err = getPassword()
			if err != nil {
				return err
			}
		}
		newCfg, err := newAuthConfig(existing.Username, password)
		if err != nil {
			return err
		}
		cfg = newCfg
	default: // set-auth
		username := strings.TrimSpace(usernameFlag)
		if username == "" {
			var err error
			username, err = promptUsername()
			if err != nil {
				return err
			}
		}
		password := passwordFlag
		if password == "" {
			var err error
			password, err = getPassword()
			if err != nil {
				return err
			}
		}
		newCfg, err := newAuthConfig(username, password)
		if err != nil {
			return err
		}
		cfg = newCfg
	}
	if err := writeAuthConfig(path, cfg); err != nil {
		return err
	}
	fmt.Fprintf(out, "登录账号已保存：%s\n", cfg.Username)
	return nil
}

func runSetAuth(args []string, dir string, in io.Reader, out io.Writer) error {
	return runCredentialCommand("set-auth", args, dir, in, out)
}

func runSetPassword(args []string, dir string, in io.Reader, out io.Writer) error {
	return runCredentialCommand("set-password", args, dir, in, out)
}

func runSetUsername(args []string, dir string, in io.Reader, out io.Writer) error {
	return runCredentialCommand("set-username", args, dir, in, out)
}
